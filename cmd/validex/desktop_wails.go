//go:build !serveronly

package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"validex/internal/canbridge"
)

func runDesktopApp(portableCfg portableConfig) {
	distFS, err := frontendDistFS()
	if err != nil {
		log.Fatalf("validex: load embedded frontend assets: %v", err)
	}

	bridge := canbridge.NewBridge()
	var (
		appMu      sync.RWMutex
		wailsApp   *application.App
		mainWindow *application.WebviewWindow
	)

	getApp := func() *application.App {
		appMu.RLock()
		defer appMu.RUnlock()
		return wailsApp
	}
	getMainWindow := func() *application.WebviewWindow {
		appMu.RLock()
		defer appMu.RUnlock()
		return mainWindow
	}

	bridge.SetFileDialogs(canbridge.FileDialogCallbacks{
		Open: func(_ context.Context, title string, extensions []string) (string, error) {
			app := getApp()
			if app == nil {
				return "", nil
			}
			opts := &application.OpenFileDialogOptions{
				Title:          title,
				CanChooseFiles: true,
				Filters:        buildWailsFileFilters(extensions),
			}
			if win := getMainWindow(); win != nil {
				opts.Window = win
			}
			return app.Dialog.OpenFileWithOptions(opts).PromptForSingleSelection()
		},
		Save: func(_ context.Context, title, defaultFilename string, extensions []string) (string, error) {
			app := getApp()
			if app == nil {
				return "", nil
			}
			opts := &application.SaveFileDialogOptions{
				Title:                title,
				Filename:             defaultFilename,
				CanCreateDirectories: true,
				Filters:              buildWailsFileFilters(extensions),
			}
			if win := getMainWindow(); win != nil {
				opts.Window = win
			}
			return app.Dialog.SaveFileWithOptions(opts).PromptForSingleSelection()
		},
	})

	handlerCtx, cancelHandler := context.WithCancel(context.Background())
	handler, err := newDesktopHandler(handlerCtx, distFS, bridge, func(text string) bool {
		app := getApp()
		if app == nil {
			return false
		}
		return app.Clipboard.SetText(text)
	})
	if err != nil {
		cancelHandler()
		log.Fatalf("validex: initialize desktop bridge: %v", err)
	}

	singleInstanceID := "com.validex.Validex"
	if portableCfg.Portable {
		// Allow portable instances with distinct data directories to run independently.
		singleInstanceID = fmt.Sprintf("com.validex.Validex.portable.%x", fnv64a(portableCfg.DataDir))
	}

	app := application.New(application.Options{
		Name:        "Validex",
		Description: "Compact API Workbench & JSON Lab",
		Icon:        embeddedAppIcon,
		Assets: application.AssetOptions{
			Handler:        handler,
			DisableLogging: true,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: singleInstanceID,
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				if win := getMainWindow(); win != nil {
					win.Restore()
					win.Show()
					win.Focus()
				}
			},
		},
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyRegular,
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(portableCfg.DataDir, "webview2"),
		},
		Linux: application.LinuxOptions{
			ApplicationID: "com.validex.Validex",
			ProgramName:   "Validex",
		},
		OnShutdown: func() {
			cancelHandler()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if closeErr := handler.Close(shutdownCtx); closeErr != nil {
				log.Printf("validex: shutdown warning: %v", closeErr)
			}
		},
	})

	appMu.Lock()
	wailsApp = app
	appMu.Unlock()

	savedBounds := loadWindowState(portableCfg.DataDir)
	winOpts := application.WebviewWindowOptions{
		Name:               "main",
		Title:              windowTitle(portableCfg.Portable),
		Width:              savedBounds.Width,
		Height:             savedBounds.Height,
		MinWidth:           minWindowWidth,
		MinHeight:          minWindowHeight,
		URL:                "/",
		BackgroundColour:   application.NewRGB(13, 17, 23),
		ZoomControlEnabled: true,
	}
	if savedBounds.Maximized {
		winOpts.StartState = application.WindowStateMaximised
	} else {
		winOpts.StartState = application.WindowStateNormal
	}
	if savedBounds.HasPosition {
		winOpts.InitialPosition = application.WindowXY
		winOpts.X = savedBounds.X
		winOpts.Y = savedBounds.Y
	} else {
		winOpts.InitialPosition = application.WindowCentered
	}

	win := app.Window.NewWithOptions(winOpts)
	appMu.Lock()
	mainWindow = win
	appMu.Unlock()

	win.RegisterHook(events.Common.WindowClosing, func(_ *application.WindowEvent) {
		width, height := win.Size()
		x, y := win.Position()
		state := windowState{
			Width:       width,
			Height:      height,
			X:           x,
			Y:           y,
			HasPosition: true,
			Maximized:   win.IsMaximised(),
		}
		_ = saveWindowState(portableCfg.DataDir, state)
	})

	installDesktopMenu(app, win, portableCfg)

	if err := app.Run(); err != nil {
		log.Fatalf("validex: runtime error: %v", err)
	}
}

func windowTitle(portable bool) string {
	if portable {
		return "Validex (Portable)"
	}
	return "Validex"
}

func buildWailsFileFilters(extensions []string) []application.FileFilter {
	if len(extensions) == 0 {
		return nil
	}
	patterns := make([]string, 0, len(extensions))
	labels := make([]string, 0, len(extensions))
	for _, raw := range extensions {
		ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), ".")
		if ext == "" {
			continue
		}
		patterns = append(patterns, "*."+ext)
		labels = append(labels, strings.ToUpper(ext))
	}
	if len(patterns) == 0 {
		return nil
	}
	return []application.FileFilter{
		{
			DisplayName: fmt.Sprintf("Supported Files (%s)", strings.Join(labels, ", ")),
			Pattern:     strings.Join(patterns, ";"),
		},
		{
			DisplayName: "All Files (*.*)",
			Pattern:     "*.*",
		},
	}
}

func installDesktopMenu(app *application.App, win *application.WebviewWindow, portableCfg portableConfig) {
	menu := app.Menu.New()
	if runtime.GOOS == "darwin" {
		menu.AddRole(application.AppMenu)
	}

	fileMenu := menu.AddSubmenu("File")
	dataLabel := "Open Data Folder"
	if portableCfg.Portable {
		dataLabel = "Open Portable Data Folder"
	}
	fileMenu.Add(dataLabel).OnClick(func(_ *application.Context) {
		_ = openPathInOS(portableCfg.DataDir)
	})
	fileMenu.AddSeparator()
	fileMenu.Add("Reload Workspace").SetAccelerator("CmdOrCtrl+Shift+R").OnClick(func(_ *application.Context) {
		if win != nil {
			win.Reload()
		}
	})
	if runtime.GOOS != "darwin" {
		fileMenu.AddSeparator()
		fileMenu.Add("Quit").SetAccelerator("CmdOrCtrl+Q").OnClick(func(_ *application.Context) {
			app.Quit()
		})
	}

	menu.AddRole(application.EditMenu)

	viewMenu := menu.AddSubmenu("View")
	viewMenu.Add("Zoom In").SetAccelerator("CmdOrCtrl+=").OnClick(func(_ *application.Context) {
		if win != nil {
			win.ZoomIn()
		}
	})
	viewMenu.Add("Zoom Out").SetAccelerator("CmdOrCtrl+-").OnClick(func(_ *application.Context) {
		if win != nil {
			win.ZoomOut()
		}
	})
	viewMenu.Add("Reset Zoom").SetAccelerator("CmdOrCtrl+0").OnClick(func(_ *application.Context) {
		if win != nil {
			win.ZoomReset()
		}
	})

	menu.AddRole(application.WindowMenu)
	app.Menu.Set(menu)
}

func fnv64a(input string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var hash uint64 = offset64
	for i := 0; i < len(input); i++ {
		hash ^= uint64(input[i])
		hash *= prime64
	}
	return hash
}
