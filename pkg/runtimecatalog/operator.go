package runtimecatalog

import (
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/relux-works/haligward-pantheon/internal/launchenv"
)

const (
	maxCatalogBytes      = 1 << 20
	legacyCatalogSubject = "legacy_curator_catalog_present"
)

// ResolveOperatorConfigDir uses only the launch environment's effective HOME.
// Whitespace in a directory name is significant.
func ResolveOperatorConfigDir(env []string) (dir string, home string, ok bool) {
	home, ok = launchenv.LookupEffective(env, "HOME")
	if !ok || home == "" {
		return "", "", false
	}
	return filepath.Join(home, ".haligward"), home, true
}

// CheckNoLegacyCatalog refuses any legacy directory entry, including a broken
// symlink. Its target and contents are never read.
func CheckNoLegacyCatalog(env []string) error {
	_, home, ok := ResolveOperatorConfigDir(env)
	if !ok {
		return nil
	}
	_, err := os.Lstat(filepath.Join(home, ".curator", CatalogFile))
	switch {
	case err == nil:
		return refuse(RefusalConflicting, CatalogFile, legacyCatalogSubject)
	case os.IsNotExist(err):
		return nil
	default:
		return refuse(RefusalReadFailed, CatalogFile, "")
	}
}

// LoadOperatorModelCatalog checks migration even when no new catalog exists.
func LoadOperatorModelCatalog(env []string) (ModelCatalog, error) {
	if err := CheckNoLegacyCatalog(env); err != nil {
		return ModelCatalog{}, err
	}
	dir, _, ok := ResolveOperatorConfigDir(env)
	if !ok {
		return ModelCatalog{}, nil
	}
	return LoadModelCatalog(dir)
}

// Open without following the leaf or blocking on a FIFO. Check and read the
// same descriptor, limiting the read even if the file grows after Stat.
func readStrictOptionalRegularFile(path string, maxBytes int64) ([]byte, bool, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, refuse(RefusalReadFailed, path, "")
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return nil, false, refuse(RefusalReadFailed, path, "")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || int64(len(data)) > maxBytes {
		return nil, false, refuse(RefusalReadFailed, path, "")
	}
	return data, true, nil
}
