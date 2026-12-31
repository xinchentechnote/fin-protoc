package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

type generatedFiles struct {
	lang, path string
	files      map[string][]byte
}

type outputFile struct {
	lang, path   string
	dest         string // absolute destination with existing symlinks resolved
	content      []byte
	original     os.FileInfo
	temp, backup string
}

// Resolve the longest existing prefix before comparing destinations. A dangling
// symlink is an error, even when the file it points at does not yet exist.
func resolveOutput(path string) (string, os.FileInfo, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", nil, err
	}
	dir := abs
	for {
		_, err := os.Lstat(dir)
		if os.IsNotExist(err) && filepath.Dir(dir) != dir {
			dir = filepath.Dir(dir)
			continue
		}
		if err != nil {
			return "", nil, err
		}
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return "", nil, err
		}
		if dir != abs {
			rel, err := filepath.Rel(dir, abs)
			return filepath.Join(real, rel), nil, err
		}
		info, err := os.Stat(real)
		return real, info, err
	}
}

// Cache parent directories only for the lifetime of one plan. Each file
// still needs its own lookup because it can itself be a symlink.
type outputDirs map[string]string

func (dirs outputDirs) resolve(path string) (string, os.FileInfo, error) {
	dir := filepath.Dir(path)
	real, ok := dirs[dir]
	if !ok {
		var err error
		real, _, err = resolveOutput(dir)
		if err != nil {
			return "", nil, err
		}
		dirs[dir] = real
	}
	dest := filepath.Join(real, filepath.Base(path))
	info, err := os.Lstat(dest)
	if os.IsNotExist(err) {
		return dest, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return resolveOutput(dest)
	}
	return dest, info, nil
}

// Check every language before creating directories or replacing files. Sharing
// a directory is fine as long as each destination has exactly one owner.
func planOutputs(input string, outputs []generatedFiles) ([]*outputFile, error) {
	var source os.FileInfo
	if input != "" && len(outputs) != 0 {
		var err error
		source, err = os.Stat(input)
		if err != nil {
			return nil, err
		}
	}
	count := 0
	for _, group := range outputs {
		count += len(group.files)
	}
	plan := make([]*outputFile, 0, count)
	owners := make(map[string]*outputFile, count)
	dirs := make(outputDirs)
	for _, group := range outputs {
		for _, name := range slices.Sorted(maps.Keys(group.files)) {
			if !filepath.IsLocal(name) {
				return nil, fmt.Errorf("invalid %s output name %q", group.lang, name)
			}
			path := filepath.Join(group.path, name)
			dest, info, err := dirs.resolve(path)
			if err != nil {
				return nil, fmt.Errorf("write error for %s at %s: %w", group.lang, path, err)
			}
			if source != nil && info != nil && os.SameFile(source, info) {
				return nil, fmt.Errorf("%s output %s would overwrite input %s", group.lang, path, input)
			}
			if first := owners[dest]; first != nil {
				return nil, fmt.Errorf("conflicting output paths: %s %s and %s %s", first.lang, first.path, group.lang, path)
			}
			file := &outputFile{lang: group.lang, path: path, dest: dest, original: info, content: group.files[name]}
			owners[dest] = file
			plan = append(plan, file)
		}
	}
	for _, file := range plan {
		for dir := filepath.Dir(file.dest); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if parent := owners[dir]; parent != nil {
				return nil, fmt.Errorf("%s output %s is a directory for %s output %s", parent.lang, parent.path, file.lang, file.path)
			}
		}
	}
	return plan, nil
}

func writeOutputs(input string, outputs []generatedFiles) error {
	plan, err := planOutputs(input, outputs)
	if err != nil {
		return err
	}
	if err := publishFiles(plan, os.Rename); err != nil {
		return err
	}
	for _, file := range plan {
		fmt.Println("Generated code for packet:", file.path)
	}
	return nil
}

// Formatting uses the same single-file staging and replacement as compilation.
func writeFileAtomically(path string, content []byte) error {
	dest, info, err := resolveOutput(path)
	if err != nil {
		return err
	}
	file := &outputFile{path: path, dest: dest, original: info, content: content}
	if err := file.stage(); err != nil {
		return err
	}
	defer os.Remove(file.temp)
	return os.Rename(file.temp, file.dest)
}

// Stage beside the destination so replacement is a same-filesystem rename.
func (f *outputFile) stage() error {
	mode := os.FileMode(0666)
	if f.original != nil {
		mode = f.original.Mode().Perm()
		if !f.original.Mode().IsRegular() || mode&0222 == 0 {
			return fmt.Errorf("%s is not a writable regular file", f.path)
		}
		// Rename only checks directory permissions. Also check file access.
		handle, err := os.OpenFile(f.dest, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		if err := handle.Close(); err != nil {
			return err
		}
	}
	name := filepath.Join(filepath.Dir(f.dest), ".fin-protoc-"+rand.Text())
	tmp, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	// Apply umask to new files and preserve the mode of existing files.
	if _, err = tmp.Write(f.content); err == nil && f.original != nil {
		err = tmp.Chmod(mode)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return errors.Join(err, os.Remove(name))
	}
	f.temp = name
	return nil
}
