package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewStoreMigratesLegacyPortableData(t *testing.T) {
	root := t.TempDir()
	legacyDir := filepath.Join(root, "legacy")
	portableDir := filepath.Join(root, "portable", "data")
	if err := os.MkdirAll(filepath.Join(legacyDir, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	legacyFiles := map[string]string{
		"config.json":                           `{"version":1,"mode":"direct","mixedListen":"127.0.0.1:30000"}`,
		"system-proxy-backup.json":              `{"proxyEnable":0}`,
		filepath.Join("rules", "chn_ip.txt"):    "1.0.1.0/24\n",
		filepath.Join("rules", "chn_ip_v6.txt"): "240e::/16\n",
	}
	for relativePath, content := range legacyFiles {
		if err := os.WriteFile(filepath.Join(legacyDir, relativePath), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	store, err := newStore(portableDir, legacyDir)
	if err != nil {
		t.Fatal(err)
	}
	if store.Dir() != portableDir {
		t.Fatalf("store directory = %q, want %q", store.Dir(), portableDir)
	}
	for relativePath, want := range legacyFiles {
		data, err := os.ReadFile(filepath.Join(portableDir, relativePath))
		if err != nil {
			t.Fatalf("read migrated %s: %v", relativePath, err)
		}
		if string(data) != want {
			t.Fatalf("migrated %s = %q, want %q", relativePath, data, want)
		}
	}
}

func TestNewStoreDoesNotOverwritePortableConfig(t *testing.T) {
	root := t.TempDir()
	legacyDir := filepath.Join(root, "legacy")
	portableDir := filepath.Join(root, "portable", "data")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(portableDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(portableDir, "config.json"), []byte("portable"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := newStore(portableDir, legacyDir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(portableDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "portable" {
		t.Fatalf("portable config was overwritten: %q", data)
	}
}
