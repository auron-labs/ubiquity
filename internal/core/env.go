package core

import (
	"os"
	"path/filepath"
)

// StateDir is where archives, profiles, logs and backups live. An explicitly
// empty UNISON remains empty rather than selecting a default.
func StateDir() string {
	if dir, ok := os.LookupEnv("UNISON"); ok {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".unison"
	}
	return filepath.Join(home, ".unison")
}

// CanonicalHostName names this host in archive identities.
func CanonicalHostName() string {
	if host, ok := os.LookupEnv("UNISONLOCALHOSTNAME"); ok {
		return host
	}
	host, _ := os.Hostname()
	return host
}
