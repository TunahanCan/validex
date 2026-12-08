//go:build !linux && !darwin && !windows

package cli

import "os"

func replacePerformanceOutputFile(source string, target string) error {
	return os.Rename(source, target)
}

func syncPerformanceOutputDirectory(string) error {
	return nil
}
