package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Track only directories we created. On failure remove them in reverse order,
// leaving existing directories and any unrelated files alone.
func createOutputDir(dir string, created *[]string) error {
	info, err := os.Stat(dir)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", dir)
		}
		return nil
	}
	if !os.IsNotExist(err) || dir == filepath.Dir(dir) {
		return err
	}
	if err := createOutputDir(filepath.Dir(dir), created); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0755); err != nil {
		return err
	}
	*created = append(*created, dir)
	return nil
}

type contentComparer struct {
	buf []byte
}

// Compare in bounded chunks, reusing the buffer across the batch. If reading
// fails, fall back to the usual staging and permission checks.
func (c *contentComparer) matches(f *outputFile) bool {
	if f.original == nil || !f.original.Mode().IsRegular() || f.original.Size() != int64(len(f.content)) {
		return false
	}
	in, err := os.Open(f.dest)
	if err != nil {
		return false
	}
	defer in.Close()
	if c.buf == nil {
		c.buf = make([]byte, 32*1024)
	}
	for data := f.content; len(data) > 0; {
		n := min(len(data), len(c.buf))
		if _, err := io.ReadFull(in, c.buf[:n]); err != nil || !bytes.Equal(data[:n], c.buf[:n]) {
			return false
		}
		data = data[n:]
	}
	return true
}

// Stage the changed files first. Hard links keep the original files available
// for rollback without removing their public names before each atomic rename.
func publishFiles(plan []*outputFile, replace func(string, string) error) (err error) {
	var created []string
	var pending, unchanged []*outputFile
	var comparer contentComparer
	defer func() {
		failed := err != nil
		for _, file := range pending {
			for _, name := range []string{file.temp, file.backup} {
				if name != "" {
					if cleanupErr := os.Remove(name); cleanupErr != nil {
						err = errors.Join(err, cleanupErr)
					}
				}
			}
		}
		if failed {
			for i := len(created) - 1; i >= 0; i-- {
				err = errors.Join(err, os.Remove(created[i]))
			}
		}
	}()
	for _, file := range plan {
		if comparer.matches(file) {
			unchanged = append(unchanged, file)
			continue
		}
		pending = append(pending, file)
		if err := createOutputDir(filepath.Dir(file.dest), &created); err != nil {
			return fmt.Errorf("write error for %s: create directory: %w", file.lang, err)
		}
		if err := file.stage(); err != nil {
			return fmt.Errorf("write error for %s at %s: %w", file.lang, file.path, err)
		}
		if file.original != nil && len(plan) > 1 {
			if err := file.saveOriginal(); err != nil {
				return fmt.Errorf("write error for %s: back up %s: %w", file.lang, file.path, err)
			}
		}
	}
	for i, file := range pending {
		// Also catches paths that differ only by case on a case-insensitive volume.
		if err := file.checkDestination(); err != nil {
			return errors.Join(err, rollback(pending[:i]))
		}
		if err := replace(file.temp, file.dest); err != nil {
			return errors.Join(fmt.Errorf("write error for %s at %s: %w", file.lang, file.path, err), rollback(pending[:i]))
		}
		file.temp = ""
	}
	// A replacement can also affect an unchanged path on a case-insensitive
	// filesystem. Validate these last while all backups are still available.
	for _, file := range unchanged {
		if err := file.checkDestination(); err != nil {
			return errors.Join(err, rollback(pending))
		}
	}
	return nil
}

// Prefer a hard link for a constant-space backup. When links are unavailable,
// stage a separate copy, preserving the original permissions.
func (f *outputFile) saveOriginal() error {
	backup := f.temp + ".bak"
	if err := os.Link(f.dest, backup); err == nil {
		f.backup = backup
		return nil
	}
	data, err := os.ReadFile(f.dest)
	if err != nil {
		return err
	}
	snapshot := outputFile{path: f.path, dest: f.dest, content: data, original: f.original}
	if err := snapshot.stage(); err != nil {
		return err
	}
	f.backup = snapshot.temp
	return nil
}

func (f *outputFile) checkDestination() error {
	current, err := os.Lstat(f.dest)
	if os.IsNotExist(err) && f.original == nil {
		return nil
	}
	if err != nil {
		return err
	}
	if f.original == nil || !os.SameFile(f.original, current) ||
		f.original.Size() != current.Size() || !f.original.ModTime().Equal(current.ModTime()) {
		return fmt.Errorf("%s output %s changed during generation or conflicts with another output", f.lang, f.path)
	}
	return nil
}

// Restore in reverse order. Keep any backup we could not restore and report
// its location so it can be recovered manually.
func rollback(written []*outputFile) error {
	var result error
	for i := len(written) - 1; i >= 0; i-- {
		file := written[i]
		if file.backup == "" {
			if err := os.Remove(file.dest); err != nil {
				result = errors.Join(result, fmt.Errorf("roll back %s: %w", file.path, err))
			}
			continue
		}
		if err := os.Rename(file.backup, file.dest); err != nil {
			result = errors.Join(result, fmt.Errorf("restore %s from %s: %w", file.path, file.backup, err))
		}
		file.backup = ""
	}
	return result
}
