package prefs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	profileschema "github.com/aaronflorey/unison-rs/pkl"
	"github.com/apple/pkl-go/pkl"
	"golang.org/x/sys/unix"
)

const (
	ignoreBytes       = "~unison-bytes:"
	ignoreBeginMarker = "// unison-rs interactive ignores: begin"
	ignoreEndMarker   = "// unison-rs interactive ignores: end"
	ignoreBegin       = ignoreBeginMarker + "\ninteractiveIgnore {\n"
	ignoreEnd         = "}\n" + ignoreEndMarker + "\n"
)

func decodeIgnoreRule(rule string) (string, error) {
	if !strings.HasPrefix(rule, ignoreBytes) {
		return rule, nil
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(rule, ignoreBytes))
	if err != nil {
		return "", fmt.Errorf("invalid interactive ignore rule: %w", err)
	}
	return string(b), nil
}

// Rules Pkl cannot hold (invalid UTF-8), and rules that would be mistaken for
// encoded ones, are stored base64-encoded.
func pklIgnoreString(rule string) string {
	if !utf8.ValidString(rule) || strings.HasPrefix(rule, ignoreBytes) {
		rule = ignoreBytes + base64.StdEncoding.EncodeToString([]byte(rule))
	}
	return pklString(rule)
}

// Link a complete file into place without replacing another writer's file.
func createProfileFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".unison.profile-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(f.Name(), path)
}

func profileSchema(dir string) (string, error) {
	data := []byte(profileschema.Profile)
	sum := sha256.Sum256(data)
	name := fmt.Sprintf(".unison.schema-%x.pkl", sum[:8])
	path := filepath.Join(dir, name)
	if err := createProfileFile(path, data); err != nil && !os.IsExist(err) {
		return "", err
	}
	actual, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !bytes.Equal(actual, data) {
		return "", fmt.Errorf("profile schema cache has unexpected contents: %s", path)
	}
	return name, nil
}

func validateIgnoreProfile(ctx context.Context, path, content string) error {
	evaluator, err := pkl.NewEvaluator(ctx, pkl.PreconfiguredOptions, profileEvaluatorOptions)
	if err != nil {
		return err
	}
	defer evaluator.Close()
	source := pkl.FileSource(path)
	source.Contents = content
	var rules []string
	return evaluator.EvaluateExpression(ctx, source, "interactiveIgnore", &rules)
}

// AddIgnore appends a PRF assignment or extends the managed Pkl listing.
func AddIgnore(ctx context.Context, stateDir, profile, destination, rule string) (string, error) {
	path := ProfilePath(stateDir, profile)
	if destination != "" {
		target := ProfilePath(stateDir, destination)
		ext := filepath.Ext(destination)
		if _, err := os.Stat(target); os.IsNotExist(err) && ext != ".pkl" && ext != ".prf" {
			if legacy, _ := isPRF(path); legacy {
				target = filepath.Join(stateDir, destination+".prf")
			}
		}
		path = target
	}
	legacy, err := isPRF(path)
	if err != nil {
		return path, err
	}
	if legacy {
		if strings.ContainsRune(rule, '\n') {
			return path, errors.New("a PRF ignore rule must fit on one line")
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
		if err != nil {
			return path, err
		}
		_, err = f.WriteString("\nignore = " + rule + "\n")
		closeErr := f.Close()
		if err != nil {
			return path, err
		}
		return path, closeErr
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	entry := "  " + pklIgnoreString(rule) + "\n"
	for {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if os.IsNotExist(err) {
			schema, schemaErr := profileSchema(filepath.Dir(path))
			if schemaErr != nil {
				return path, schemaErr
			}
			content := "amends " + pklString(schema) + "\n\n" + ignoreBegin + entry + ignoreEnd
			if err := validateIgnoreProfile(ctx, path, content); err != nil {
				return path, err
			}
			if err := createProfileFile(path, []byte(content)); os.IsExist(err) {
				continue
			} else {
				return path, err
			}
		}
		if err != nil {
			return path, err
		}
		err = func() error {
			defer f.Close()
			for {
				err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
				if err == nil {
					break
				}
				if err != unix.EAGAIN && err != unix.EWOULDBLOCK {
					return err
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(50 * time.Millisecond):
				}
			}
			defer func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN) }()
			original, err := io.ReadAll(f)
			if err != nil {
				return err
			}
			pos := len(original)
			addition := "\n" + ignoreBegin + entry + ignoreEnd
			if end, found, err := ignoreBlockEnd(string(original)); err != nil {
				return err
			} else if found {
				pos, addition = end, entry
				if pos > 0 && original[pos-1] != '\n' {
					addition = "\n" + addition
				}
			}
			candidate := string(original[:pos]) + addition + string(original[pos:])
			if err := validateIgnoreProfile(ctx, path, candidate); err != nil {
				return err
			}
			latest, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			opened, err := f.Stat()
			if err != nil {
				return err
			}
			if !os.SameFile(info, opened) || !bytes.Equal(latest, original) {
				return errors.New("profile changed while saving an ignore rule")
			}
			if _, err := f.WriteAt([]byte(candidate[pos:]), int64(pos)); err != nil {
				// The original prefix never changes; restore the old suffix on failure.
				truncateErr := f.Truncate(int64(len(original)))
				_, restoreErr := f.WriteAt(original[pos:], int64(pos))
				if truncateErr != nil || restoreErr != nil {
					return fmt.Errorf("saving ignore: %w; restoring profile: %w, %w", err, truncateErr, restoreErr)
				}
				return err
			}
			return f.Sync()
		}()
		return path, err
	}
}
