package main

import (
	"crypto/rand"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

// Write in stable order so diagnostics and the first failing path are reproducible.
func writeGeneratedFiles(dir string, files map[string][]byte) error {
	for _, name := range slices.Sorted(maps.Keys(files)) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return fmt.Errorf("create directory: %w", err)
		}
		if err := writeFileAtomically(path, files[name]); err != nil {
			return fmt.Errorf("write file: %w", err)
		}
		fmt.Println("Generated code for packet:", path)
	}
	return nil
}

// Write beside the destination so a failed write cannot truncate the original.
func writeFileAtomically(path string, content []byte) error {
	mode := os.FileMode(0666)
	existing := false
	if _, err := os.Lstat(path); err == nil {
		// Replace the target, preserving any symlink used to open it.
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		existing = true
		mode = info.Mode().Perm()
		if !info.Mode().IsRegular() || mode&0222 == 0 {
			return fmt.Errorf("%s is not a writable regular file", path)
		}
		// Rename only checks directory permissions. Also check file access.
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	// Let the process umask apply to new files. An existing file's original
	// permissions are restored after writing, even under a stricter umask.
	name := filepath.Join(filepath.Dir(path), ".fin-protoc-"+rand.Text())
	tmp, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(content); err == nil && existing {
		err = tmp.Chmod(mode)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
