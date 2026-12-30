package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/xinchentechnote/fin-protoc/internal/parser"
)

var file string
var dsl string

var formatCmd = &cobra.Command{
	Use:   "format",
	Short: "Format packet DSL string",
	Args:  cobra.NoArgs, // No arguments expected in the command
	RunE: func(cmd *cobra.Command, args []string) error {
		var inputDsl string

		// Check if dsl string is provided
		if dsl != "" {
			inputDsl = dsl
		} else if file != "" {
			// If file path is provided, read from the file
			data, err := os.ReadFile(file)
			if err != nil {
				return fmt.Errorf("read file: %w", err)
			}
			inputDsl = string(data)
		} else {
			return fmt.Errorf("please provide a DSL string or a file path")
		}

		// Now format the DSL string
		result, err := parser.FormatPacketDsl(inputDsl)
		if err != nil {
			return fmt.Errorf("format DSL: %w", err)
		}
		if file != "" {
			if dsl == "" && result == inputDsl {
				return nil
			}
			if err := writeFormattedFile(file, result); err != nil {
				return fmt.Errorf("write formatted DSL: %w", err)
			}
		} else {
			fmt.Println(result)
		}
		return nil
	},
}

// Write beside the destination so a failed write cannot truncate the original.
func writeFormattedFile(path, content string) error {
	mode := os.FileMode(0644)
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

	tmp, err := os.CreateTemp(filepath.Dir(path), ".fin-protoc-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.WriteString(content); err == nil {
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

func init() {
	formatCmd.Flags().StringVarP(&file, "file", "f", "", "Path to the DSL file")
	formatCmd.Flags().StringVarP(&dsl, "dsl", "d", "", "DSL string to format")
	rootCmd.AddCommand(formatCmd)
}
