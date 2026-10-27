package session

import (
	"encoding/hex"
	"encoding/json"
	"io"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/state"
)

type archiveDumpEntry struct {
	Path        string         `json:"path"`
	PathBytes   []byte         `json:"pathBytes,omitempty"`
	Type        string         `json:"type"`
	Props       core.Props     `json:"props"`
	Fingerprint string         `json:"fingerprint"`
	Pseudo      bool           `json:"pseudo,omitempty"`
	StampKind   core.StampKind `json:"stampKind"`
	StampValue  int64          `json:"stampValue"`
	Link        string         `json:"link,omitempty"`
	LinkBytes   []byte         `json:"linkBytes,omitempty"`
}

func invalidBytes(value string) []byte {
	if !utf8.ValidString(value) {
		return []byte(value)
	}
	return nil
}

func dumpArchive(target replica.Target, dir, name string, names [2]string, entries map[string]*state.Entry) error {
	_, hash := archiveNameRecord(name, names)
	var paths []string
	for path := range entries {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	rows := make([]archiveDumpEntry, 0, len(paths))
	for _, path := range paths {
		entry := entries[path]
		rows = append(rows, archiveDumpEntry{
			Path: path, PathBytes: invalidBytes(path), Type: entry.Typ.String(), Props: entry.Desc,
			Fingerprint: hex.EncodeToString(entry.Fp[:]), Pseudo: entry.Pseudo, StampKind: entry.StampKind, StampValue: entry.StampVal,
			Link: entry.Link, LinkBytes: invalidBytes(entry.Link),
		})
	}
	data := struct {
		Format    string             `json:"format"`
		Root      string             `json:"root"`
		RootBytes []byte             `json:"rootBytes,omitempty"`
		WrittenAt string             `json:"writtenAt"`
		NoArchive bool               `json:"noArchive"`
		Entries   []archiveDumpEntry `json:"entries"`
	}{"unison-go archive dump v1", name, invalidBytes(name), time.Now().UTC().Format(time.RFC3339Nano), len(entries) == 0, rows}
	reader, writer := io.Pipe()
	encoded := make(chan error, 1)
	go func() {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		err := encoder.Encode(data)
		_ = writer.CloseWithError(err)
		encoded <- err
	}()
	err := target.DumpArchive(dir, "ar"+hash+".unison.dump", reader)
	_ = reader.CloseWithError(err)
	encodeErr := <-encoded
	if err != nil {
		return err
	}
	return encodeErr
}
