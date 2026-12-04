package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"validex/internal/appidentity"
	"validex/internal/uibuild"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: validex-build <frontend|mac-app|mac-dmg|portable|portable-server|server-start|server-status|server-stop|clean> [flags]")
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	switch cmd {
	case "frontend":
		runFrontend(args)
	case "mac-app":
		runMacApp(args)
	case "mac-dmg":
		runMacDMG(args)
	case "portable":
		runPortable(args)
	case "portable-server":
		runPortableServer(args)
	case "server-start":
		runServerStart(args)
	case "server-status":
		runServerStatus(args)
	case "server-stop":
		runServerStop(args)
	case "clean":
		runClean()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		os.Exit(2)
	}
}

func runFrontend(args []string) {
	fs := flag.NewFlagSet("frontend", flag.ExitOnError)
	dev := fs.Bool("dev", false, "emit development build with source maps")
	frontendDir := fs.String("frontend", filepath.Join("cmd", "validex", "frontend"), "frontend source directory")
	outDir := fs.String("out", filepath.Join("cmd", "validex", "frontend", "dist"), "output directory")
	_ = fs.Parse(args)

	res, err := uibuild.BuildFrontend(uibuild.Options{
		FrontendDir: *frontendDir,
		OutputDir:   *outDir,
		Development: *dev,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "validex-build frontend: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Built frontend with Go esbuild at %s (app.js: %.1f KiB, styles.css: %.1f KiB)\n",
		res.OutputDir, float64(res.JSBytes)/1024, float64(res.CSSBytes)/1024)
}

func runMacApp(args []string) {
	fs := flag.NewFlagSet("mac-app", flag.ExitOnError)
	binary := fs.String("binary", filepath.Join("build", "bin", "validex"), "compiled desktop binary")
	version := fs.String("version", appidentity.DefaultVersion(), "application version")
	out := fs.String("out", filepath.Join("build", "bin", "Validex.app"), "output .app bundle path")
	_ = fs.Parse(args)

	manifest, err := appidentity.ReadManifest()
	if err != nil {
		fmt.Fprintf(os.Stderr, "validex-build mac-app: %v\n", err)
		os.Exit(1)
	}
	err = uibuild.BuildMacApp(uibuild.MacAppOptions{
		BinaryPath:      *binary,
		IconPNGPath:     filepath.Join("build", "appicon.png"),
		NoticesPath:     "THIRD_PARTY_NOTICES.md",
		OutputAppPath:   *out,
		AppName:         manifest.ApplicationName,
		BundleID:        manifest.ApplicationID,
		Version:         *version,
		SigningIdentity: os.Getenv("VALIDEX_CODESIGN_IDENTITY"),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "validex-build mac-app: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Packaged native macOS bundle at %s\n", *out)
}

func runMacDMG(args []string) {
	fs := flag.NewFlagSet("mac-dmg", flag.ExitOnError)
	appPath := fs.String("app", filepath.Join("build", "bin", "Validex.app"), "source .app bundle path")
	version := fs.String("version", appidentity.DefaultVersion(), "application version")
	arch := fs.String("arch", runtime.GOARCH, "target architecture")
	out := fs.String("out", "", "output .dmg file path")
	_ = fs.Parse(args)

	dmgPath := strings.TrimSpace(*out)
	if dmgPath == "" {
		dmgPath = filepath.Join("build", "bin", fmt.Sprintf("Validex-%s-%s.dmg", *version, *arch))
	}

	err := uibuild.BuildMacDMG(uibuild.MacDMGOptions{
		AppPath:       *appPath,
		OutputDMGPath: dmgPath,
		VolumeName:    "Validex",
		NoticesPath:   "THIRD_PARTY_NOTICES.md",
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "validex-build mac-dmg: %v\n", err)
		os.Exit(1)
	}
	info, statErr := os.Stat(dmgPath)
	if statErr == nil {
		fmt.Printf("Packaged macOS DMG installer at %s (%.1f MiB)\n", dmgPath, float64(info.Size())/(1024*1024))
		return
	}
	fmt.Printf("Packaged macOS DMG installer at %s\n", dmgPath)
}

func runPortable(args []string) {
	fs := flag.NewFlagSet("portable", flag.ExitOnError)
	version := fs.String("version", appidentity.DefaultVersion(), "application version")
	targetOS := fs.String("os", runtime.GOOS, "target OS")
	targetArch := fs.String("arch", runtime.GOARCH, "target arch")
	_ = fs.Parse(args)

	appPath := filepath.Join("build", "bin", "validex")
	cliPath := filepath.Join("build", "bin", "validex-cli")
	switch *targetOS {
	case "darwin":
		appPath = filepath.Join("build", "bin", "Validex.app")
	case "windows":
		appPath = filepath.Join("build", "bin", "validex.exe")
		cliPath = filepath.Join("build", "bin", "validex-cli.exe")
	}

	if _, err := os.Stat(cliPath); err != nil {
		cliPath = ""
	}

	outDir := filepath.Join("build", "bin", fmt.Sprintf("Validex-portable-%s-%s-%s", *version, *targetOS, *targetArch))
	archive, err := uibuild.BuildPortable(uibuild.PortableOptions{
		AppPath:       appPath,
		CLIPath:       cliPath,
		NoticesPath:   "THIRD_PARTY_NOTICES.md",
		OutputDir:     outDir,
		Version:       *version,
		TargetOS:      *targetOS,
		TargetArch:    *targetArch,
		CreateArchive: true,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "validex-build portable: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Packaged portable Validex %s:\n  Folder:  %s\n  Archive: %s\n", *version, outDir, archive)
}

func runPortableServer(args []string) {
	fs := flag.NewFlagSet("portable-server", flag.ExitOnError)
	binary := fs.String("binary", "", "path to compiled serveronly binary")
	version := fs.String("version", appidentity.DefaultVersion(), "application version")
	targetOS := fs.String("os", runtime.GOOS, "target OS")
	targetArch := fs.String("arch", runtime.GOARCH, "target arch")
	_ = fs.Parse(args)

	binPath := strings.TrimSpace(*binary)
	if binPath == "" {
		binPath = filepath.Join("build", "bin", "validex-server")
		if *targetOS == "windows" {
			binPath = filepath.Join("build", "bin", "validex-server.exe")
		}
	}

	outDir := filepath.Join("build", "bin", fmt.Sprintf("Validex-server-portable-%s-%s-%s", *version, *targetOS, *targetArch))
	archive, err := uibuild.BuildPortableServer(uibuild.PortableServerOptions{
		ServerBinaryPath: binPath,
		NoticesPath:      "THIRD_PARTY_NOTICES.md",
		OutputDir:        outDir,
		Version:          *version,
		TargetOS:         *targetOS,
		TargetArch:       *targetArch,
		CreateArchive:    true,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "validex-build portable-server: %v\n", err)
		os.Exit(1)
	}
	info, statErr := os.Stat(archive)
	if statErr == nil {
		fmt.Printf("Packaged click-to-run portable server (%s/%s): %s (%.1f MiB)\n",
			*targetOS, *targetArch, archive, float64(info.Size())/(1024*1024))
		return
	}
	fmt.Printf("Packaged click-to-run portable server (%s/%s): %s\n", *targetOS, *targetArch, archive)
}

func runClean() {
	targets := []string{
		filepath.Join("build", "bin"),
		filepath.Join("build", "dev"),
		filepath.Join("build", "Validex.icns"),
		filepath.Join("build", ".validex-mac-icon.json"),
		filepath.Join("build", "test-artifacts"),
		filepath.Join("tests", "e2e", "artifacts"),
		filepath.Join("cmd", "validex", "frontend", ".dev-dist"),
		filepath.Join("cmd", "validex", "frontend", ".typescript-build"),
		filepath.Join("cmd", "validex", "frontend", "coverage"),
		"coverage.out",
		"coverage.html",
		"junit.xml",
	}

	removed := 0
	for _, target := range targets {
		if _, err := os.Stat(target); err == nil {
			if err := os.RemoveAll(target); err == nil {
				removed++
			}
		}
	}

	dist := filepath.Join("cmd", "validex", "frontend", "dist")
	if entries, err := os.ReadDir(dist); err == nil {
		for _, entry := range entries {
			if entry.Name() == ".gitkeep" {
				continue
			}
			if err := os.RemoveAll(filepath.Join(dist, entry.Name())); err == nil {
				removed++
			}
		}
	}

	// Remove stray OS/editor junk and temp files inside project folders (skipping .git).
	for _, root := range []string{"build", "cmd", "internal", "tests"} {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				return nil
			}
			if name == ".DS_Store" || strings.HasSuffix(name, ".tsbuildinfo") || strings.HasSuffix(name, ".tmp") {
				if err := os.Remove(p); err == nil {
					removed++
				}
			}
			return nil
		})
	}

	fmt.Printf("Cleaned Validex build artifacts and temporary files (%d item(s) removed).\n", removed)
}
