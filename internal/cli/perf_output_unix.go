//go:build linux || darwin

package cli

import (
	"fmt"
	"os"
)

func replacePerformanceOutputFile(source string, target string) error {
	return os.Rename(source, target)
}

func syncPerformanceOutputDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open directory: %w", err)
	}
	if err := directory.Sync(); err != nil {
		_ = directory.Close()
		return err
	}
	return directory.Close()
}
