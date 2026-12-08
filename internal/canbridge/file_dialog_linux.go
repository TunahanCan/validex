//go:build linux

package canbridge

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func openSystemFile(ctx context.Context, options fileDialogOptions) (string, error) {
	for _, tool := range []string{"zenity", "kdialog", "yad", "qarma"} {
		binary, err := exec.LookPath(tool)
		if err != nil {
			continue
		}
		return runLinuxFilePicker(ctx, binary, linuxOpenDialogArgs(tool, options)...)
	}
	return "", fmt.Errorf("no supported native file picker found; install zenity, kdialog, yad, or qarma")
}

func saveSystemFile(
	ctx context.Context,
	options fileSaveDialogOptions,
) (string, error) {
	for _, tool := range []string{"zenity", "kdialog", "yad", "qarma"} {
		binary, err := exec.LookPath(tool)
		if err != nil {
			continue
		}
		return runLinuxFilePicker(ctx, binary, linuxSaveDialogArgs(tool, options)...)
	}
	return "", fmt.Errorf("no supported native file saver found; install zenity, kdialog, yad, or qarma")
}

func linuxOpenDialogArgs(tool string, options fileDialogOptions) []string {
	patterns := fileDialogPatterns(options.Extensions)
	if tool == "kdialog" {
		return []string{"--getopenfilename", "", strings.Join(patterns, " "), "--title", options.Title}
	}
	if tool == "yad" {
		args := []string{"--file", "--title=" + options.Title}
		if len(patterns) > 0 {
			args = append(args, "--file-filter=Supported files | "+strings.Join(patterns, " "))
		}
		return args
	}
	args := []string{"--file-selection", "--title=" + options.Title}
	if len(patterns) > 0 {
		args = append(args, "--file-filter=Supported files | "+strings.Join(patterns, " "))
	}
	return args
}

func linuxSaveDialogArgs(tool string, options fileSaveDialogOptions) []string {
	patterns := fileDialogPatterns(options.Extensions)
	if tool == "kdialog" {
		return []string{
			"--getsavefilename",
			options.DefaultFilename,
			strings.Join(patterns, " "),
			"--title",
			options.Title,
		}
	}
	if tool == "yad" {
		args := []string{
			"--file",
			"--save",
			"--confirm-overwrite",
			"--title=" + options.Title,
			"--filename=" + options.DefaultFilename,
		}
		if len(patterns) > 0 {
			args = append(args, "--file-filter=Supported files | "+strings.Join(patterns, " "))
		}
		return args
	}
	args := []string{
		"--file-selection",
		"--save",
		"--confirm-overwrite",
		"--title=" + options.Title,
		"--filename=" + options.DefaultFilename,
	}
	if len(patterns) > 0 {
		args = append(args, "--file-filter=Supported files | "+strings.Join(patterns, " "))
	}
	return args
}

func fileDialogPatterns(extensions []string) []string {
	patterns := make([]string, 0, len(extensions))
	for _, extension := range extensions {
		patterns = append(patterns, "*."+strings.TrimPrefix(extension, "."))
	}
	return patterns
}

func runLinuxFilePicker(ctx context.Context, binary string, arguments ...string) (string, error) {
	path, err := runFileDialogCommand(
		ctx,
		exec.CommandContext(ctx, binary, arguments...),
	)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return "", ctx.Err()
		}
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && exitError.ExitCode() == 1 {
			return "", errFileDialogCanceled
		}
		return "", err
	}
	if path == "" {
		return "", errFileDialogCanceled
	}
	return path, nil
}
