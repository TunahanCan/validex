//go:build windows

package cli

import "golang.org/x/sys/windows"

func replacePerformanceOutputFile(source string, target string) error {
	from, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(
		from,
		to,
		windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH,
	)
}

func syncPerformanceOutputDirectory(string) error {
	return nil
}
