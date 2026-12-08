package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func writePerformanceDestination(
	ctx context.Context,
	path string,
	stdout io.Writer,
	render func(io.Writer) error,
) error {
	if render == nil {
		return errors.New("performance report renderer is not configured")
	}
	if path == "-" {
		return render(stdout)
	}
	return writePerformanceOutputAtomically(ctx, path, render)
}

func writePerformanceOutputAtomically(
	ctx context.Context,
	path string,
	render func(io.Writer) error,
) (err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	path = filepath.Clean(path)
	if path == "." || filepath.Base(path) == "." {
		return errors.New("performance output path must name a file")
	}
	if information, inspectErr := os.Lstat(path); inspectErr == nil {
		if !information.Mode().IsRegular() {
			return errors.New("performance output path is not a regular file")
		}
	} else if !errors.Is(inspectErr, os.ErrNotExist) {
		return fmt.Errorf("inspect performance output: %w", inspectErr)
	}

	directory := filepath.Dir(path)
	directoryInformation, err := os.Stat(directory)
	if err != nil {
		return fmt.Errorf("inspect performance output directory: %w", err)
	}
	if !directoryInformation.IsDir() {
		return errors.New("performance output parent is not a directory")
	}

	temporary, err := os.CreateTemp(directory, ".validex-performance-*.tmp")
	if err != nil {
		return fmt.Errorf("create performance output temporary file: %w", err)
	}
	temporaryPath := temporary.Name()
	published := false
	defer func() {
		if !published {
			_ = os.Remove(temporaryPath)
		}
	}()

	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("secure performance output temporary file: %w", err)
	}
	if err := render(temporary); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("render performance output: %w", err)
	}
	if err := ctx.Err(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync performance output: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close performance output: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := replacePerformanceOutputFile(temporaryPath, path); err != nil {
		return fmt.Errorf("publish performance output: %w", err)
	}
	published = true
	if err := syncPerformanceOutputDirectory(directory); err != nil {
		return fmt.Errorf("sync performance output directory: %w", err)
	}
	return nil
}
