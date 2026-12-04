package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	envDataDir      = "VALIDEX_DATA_DIR"
	envPortable     = "VALIDEX_PORTABLE"
	envPortableMode = "VALIDEX_PORTABLE_MODE"
	portableDirName = "ValidexData"
)

var portableMarkerFiles = []string{
	".validex-portable",
	"validex-portable",
	"validex-portable.txt",
	"portable.flag",
}

var portableDirNames = []string{
	"ValidexData",
	"data",
}

type portableConfig struct {
	Portable bool
	DataDir  string
	Reason   string
}

func resolvePortableConfig(
	args []string,
	executablePath string,
	lookupEnv func(string) string,
	goos string,
) (portableConfig, error) {
	if lookupEnv == nil {
		lookupEnv = os.Getenv
	}

	explicitDir, portableFlag := parsePortableArgs(args)
	if explicitDir != "" {
		dir, err := validateDataDir(explicitDir)
		if err != nil {
			return portableConfig{}, err
		}
		return portableConfig{Portable: true, DataDir: dir, Reason: "cli-data-dir"}, nil
	}

	if envDir := strings.TrimSpace(lookupEnv(envDataDir)); envDir != "" {
		dir, err := validateDataDir(envDir)
		if err != nil {
			return portableConfig{}, err
		}
		return portableConfig{Portable: true, DataDir: dir, Reason: "env-data-dir"}, nil
	}

	launchDir := resolvePortableLaunchDir(executablePath, goos)
	if launchDir != "" {
		if portableFlag || isTruthyEnv(lookupEnv(envPortable)) || isTruthyEnv(lookupEnv(envPortableMode)) {
			dir, err := validateDataDir(filepath.Join(launchDir, portableDirName))
			if err != nil {
				return portableConfig{}, err
			}
			reason := "env-portable"
			if portableFlag {
				reason = "cli-portable"
			}
			return portableConfig{Portable: true, DataDir: dir, Reason: reason}, nil
		}

		for _, marker := range portableMarkerFiles {
			if _, err := os.Stat(filepath.Join(launchDir, marker)); err == nil {
				dir, err := validateDataDir(filepath.Join(launchDir, portableDirName))
				if err != nil {
					return portableConfig{}, err
				}
				return portableConfig{Portable: true, DataDir: dir, Reason: "marker:" + marker}, nil
			}
		}

		for _, dirName := range portableDirNames {
			candidate := filepath.Join(launchDir, dirName)
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				dir, err := validateDataDir(candidate)
				if err != nil {
					return portableConfig{}, err
				}
				return portableConfig{Portable: true, DataDir: dir, Reason: "dir:" + dirName}, nil
			}
		}
	}

	defaultDir, err := defaultUserDataDir()
	if err != nil {
		return portableConfig{}, err
	}
	return portableConfig{Portable: false, DataDir: defaultDir, Reason: "standard"}, nil
}

func parsePortableArgs(args []string) (dataDir string, portable bool) {
	for i := 0; i < len(args); i++ {
		arg := strings.TrimSpace(args[i])
		switch {
		case arg == "--portable" || arg == "-portable":
			portable = true
		case arg == "--data-dir" && i+1 < len(args):
			dataDir = strings.TrimSpace(args[i+1])
			i++
		case strings.HasPrefix(arg, "--data-dir="):
			dataDir = strings.TrimSpace(strings.TrimPrefix(arg, "--data-dir="))
		}
	}
	return dataDir, portable
}

// resolvePortableLaunchDir returns the directory alongside the executable
// (or alongside the .app bundle on macOS when running from Validex.app/Contents/MacOS/Validex).
func resolvePortableLaunchDir(executablePath, goos string) string {
	executablePath = strings.TrimSpace(executablePath)
	if executablePath == "" {
		return ""
	}
	absExe, err := filepath.Abs(executablePath)
	if err != nil {
		return ""
	}
	exeDir := filepath.Dir(absExe)
	if goos == "darwin" {
		// Detect <parent>/Validex.app/Contents/MacOS/<binary>
		if filepath.Base(exeDir) == "MacOS" {
			contentsDir := filepath.Dir(exeDir)
			if filepath.Base(contentsDir) == "Contents" {
				bundleDir := filepath.Dir(contentsDir)
				if strings.HasSuffix(strings.ToLower(bundleDir), ".app") {
					return filepath.Dir(bundleDir)
				}
			}
		}
	}
	return exeDir
}

func defaultUserDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", fmt.Errorf("resolve user config directory: %w", err)
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "Validex"), nil
}

func validateDataDir(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("data directory path is empty")
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("resolve data directory %q: %w", trimmed, err)
	}
	cleaned := filepath.Clean(abs)
	if filepath.Dir(cleaned) == cleaned {
		return "", fmt.Errorf("refusing to use filesystem root %q as data directory", cleaned)
	}
	return cleaned, nil
}

func isTruthyEnv(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func applyPortableEnv(cfg portableConfig) error {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("create data directory %s: %w", cfg.DataDir, err)
	}
	// Verify the directory is actually writable (and chmod-able on Unix) so
	// restricted OS config directories fall back cleanly to local ValidexData/.
	if runtime.GOOS != "windows" {
		if err := os.Chmod(cfg.DataDir, 0o700); err != nil {
			return fmt.Errorf("secure data directory %s: %w", cfg.DataDir, err)
		}
	}
	probe, err := os.CreateTemp(cfg.DataDir, ".validex-write-*")
	if err != nil {
		return fmt.Errorf("verify writable data directory %s: %w", cfg.DataDir, err)
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)

	if cfg.Portable {
		if err := os.Setenv(envDataDir, cfg.DataDir); err != nil {
			return err
		}
		if err := os.Setenv(envPortableMode, "1"); err != nil {
			return err
		}
	} else {
		_ = os.Unsetenv(envPortableMode)
	}
	return nil
}

// openPathInOS opens a local folder or loopback URL using the OS default
// handler. On Windows we intentionally invoke explorer directly instead of
// `cmd /c start` or PowerShell so locked-down corporate EDR/GPO rules are not
// triggered by shell child processes.
func openPathInOS(targetPath string) error {
	if strings.TrimSpace(targetPath) == "" {
		return nil
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", targetPath).Start()
	case "windows":
		return exec.Command("explorer", targetPath).Start()
	default:
		return exec.Command("xdg-open", targetPath).Start()
	}
}
