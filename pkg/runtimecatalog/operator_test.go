package runtimecatalog

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestReadStrictOptionalRegularFile(t *testing.T) {
	for _, name := range []string{"missing", "limit", "oversize", "symlink", "dangling", "directory", "fifo", "unreadable"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, CatalogFile)
			var err error
			switch name {
			case "limit":
				err = os.WriteFile(path, make([]byte, 1<<20), 0o600)
			case "oversize":
				err = os.WriteFile(path, make([]byte, 1<<20+1), 0o600)
			case "symlink", "dangling":
				target := filepath.Join(dir, "target")
				if name == "symlink" {
					if err := os.WriteFile(target, []byte("schema_version=1"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				err = os.Symlink(target, path)
			case "directory":
				err = os.Mkdir(path, 0o700)
			case "fifo":
				err = syscall.Mkfifo(path, 0o600)
			case "unreadable":
				if os.Geteuid() == 0 {
					t.Skip("root can read mode 000")
				}
				err = os.WriteFile(path, []byte("schema_version=1"), 0)
			}
			if err != nil {
				t.Fatal(err)
			}
			data, present, err := readStrictOptionalRegularFile(path, maxCatalogBytes)
			switch name {
			case "missing":
				if data != nil || present || err != nil {
					t.Fatalf("missing: data %v, present %v, err %v", data, present, err)
				}
			case "limit":
				if len(data) != 1<<20 || !present || err != nil {
					t.Fatalf("at limit: size %d, present %v, err %v", len(data), present, err)
				}
			default:
				var refusal *Refusal
				if !errors.As(err, &refusal) || refusal.Kind != RefusalReadFailed || refusal.File != CatalogFile || data != nil {
					t.Fatalf("reader returned %d bytes and %v", len(data), err)
				}
				if _, err := LoadModelCatalog(dir); !errors.Is(err, ErrReadFailed) {
					t.Fatalf("LoadModelCatalog: %v", err)
				}
			}
		})
	}
}
