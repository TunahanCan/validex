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
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"validex/internal/canbridge"
)

const mainWindowName = "main"

func runDesktopApp(portableCfg portableConfig) {
	distFS, err := frontendDistFS()
	if err != nil {
		log.Fatalf("validex: load embedded frontend assets: %v", err)
	}

	bridge := canbridge.NewBridge()
	var (
		appMu         sync.RWMutex
		dataDirMu     sync.RWMutex
		revealMu      sync.Mutex
		wailsApp      *application.App
		mainWindow    *application.WebviewWindow
		activeDataDir = portableCfg.DataDir
		quitting      atomic.Bool
		hiddenByClose atomic.Bool
		dialogOpen    atomic.Bool
		windowOpSeq   atomic.Uint64
	)

	getActiveDataDir := func() string {
		dataDirMu.RLock()
		defer dataDirMu.RUnlock()
		return activeDataDir
	}
	setActiveDataDir := func(nextDir string) {
		dataDirMu.Lock()
		activeDataDir = nextDir
		dataDirMu.Unlock()
	}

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
	setMainWindow := func(win *application.WebviewWindow) {
		appMu.Lock()
		mainWindow = win
		appMu.Unlock()
	}

	saveCurrentWindowState := func(win *application.WebviewWindow) {
		if win == nil {
			return
		}
		width, height := win.Size()
		if !shouldPersistWindowState(width, height, win.IsMinimised(), win.IsFullscreen(), hiddenByClose.Load()) {
			return
		}
		x, y := win.Position()
		state := windowState{
			Width:       width,
			Height:      height,
			X:           x,
			Y:           y,
			HasPosition: true,
			Maximized:   win.IsMaximised(),
		}
		_ = saveWindowState(getActiveDataDir(), state)
	}

	var createMainWindow func(app *application.App) *application.WebviewWindow
	createMainWindow = func(app *application.App) *application.WebviewWindow {
		savedBounds := loadWindowState(getActiveDataDir())
		winOpts := application.WebviewWindowOptions{
			Name:               mainWindowName,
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
		setMainWindow(win)
		hiddenByClose.Store(false)

		win.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
			saveCurrentWindowState(win)

			// On macOS, clicking the red close button should keep the app running in
			// the Dock with the workspace intact instead of destroying the only
			// window and leaving a dead Dock icon. Cmd+Q / app.Quit sets quitting=true.
			if runtime.GOOS == "darwin" && !quitting.Load() {
				event.Cancel()
				seq := windowOpSeq.Add(1)
				hiddenByClose.Store(true)
				if win.IsFullscreen() {
					win.UnFullscreen()
					time.AfterFunc(550*time.Millisecond, func() {
						if !quitting.Load() && hiddenByClose.Load() && windowOpSeq.Load() == seq {
							win.Hide()
						}
					})
					return
				}
				win.Hide()
				return
			}

			if getMainWindow() == win {
				setMainWindow(nil)
			}
		})

		return win
	}

	ensureLiveMainWindow := func(app *application.App) *application.WebviewWindow {
		if app == nil {
			return nil
		}
		if existing, ok := app.Window.GetByName(mainWindowName); ok {
			if webWin, ok := existing.(*application.WebviewWindow); ok && webWin != nil {
				setMainWindow(webWin)
				return webWin
			}
		}
		return createMainWindow(app)
	}

	ensureMainWindowOnScreen := func(app *application.App, win *application.WebviewWindow) {
		if app == nil || win == nil || quitting.Load() || hiddenByClose.Load() {
			return
		}
		if win.IsMinimised() || win.IsFullscreen() || win.IsMaximised() {
			return
		}
		screens := collectDisplayRects(app)
		if len(screens) == 0 {
			return
		}
		x, y := win.Position()
		w, h := win.Size()
		if isWindowVisibleOnScreens(x, y, w, h, screens) {
			return
		}
		if primary := primaryDisplayRect(app); primary.Width > 0 && primary.Height > 0 {
			if fittedW, fittedH, changed := fitSizeToScreen(w, h, primary); changed {
				win.SetSize(fittedW, fittedH)
			}
		}
		win.Center()
	}

	revealMainWindow := func() {
		revealMu.Lock()
		defer revealMu.Unlock()

		if quitting.Load() || dialogOpen.Load() {
			return
		}
		app := getApp()
		if app == nil {
			return
		}

		windowOpSeq.Add(1)
		if runtime.GOOS == "darwin" {
			application.InvokeSync(app.Show)
		}

		win := ensureLiveMainWindow(app)
		if win == nil {
			return
		}

		hiddenByClose.Store(false)
		if win.IsMinimised() {
			win.UnMinimise()
		}
		win.Show()
		ensureMainWindowOnScreen(app, win)
		win.Focus()
	}

	requestQuit := func() {
		saveCurrentWindowState(getMainWindow())
		quitting.Store(true)
		if app := getApp(); app != nil {
			app.Quit()
		}
	}

	bridge.SetFileDialogs(canbridge.FileDialogCallbacks{
		Open: func(_ context.Context, title string, extensions []string) (string, error) {
			app := getApp()
			if app == nil {
				return "", nil
			}
			dialogOpen.Store(true)
			defer dialogOpen.Store(false)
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
			dialogOpen.Store(true)
			defer dialogOpen.Store(false)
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
		ChooseDirectory: func(_ context.Context, title, initialDir string) (string, error) {
			app := getApp()
			if app == nil {
				return "", nil
			}
			dialogOpen.Store(true)
			defer dialogOpen.Store(false)
			opts := &application.OpenFileDialogOptions{
				Title:                title,
				Directory:            initialDir,
				CanChooseDirectories: true,
				CanChooseFiles:       false,
				CanCreateDirectories: true,
			}
			if win := getMainWindow(); win != nil {
				opts.Window = win
			}
			return app.Dialog.OpenFileWithOptions(opts).PromptForSingleSelection()
		},
	})

	bridge.SetDataDirectoryCallbacks(openPathInOS, setActiveDataDir)

	bridge.SetUpdateQuitCallback(requestQuit)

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
				revealMainWindow()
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
		ShouldQuit: func() bool {
			saveCurrentWindowState(getMainWindow())
			quitting.Store(true)
			return true
		},
		OnShutdown: func() {
			quitting.Store(true)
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

	createMainWindow(app)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(_ *application.ApplicationEvent) {
		if win := getMainWindow(); win != nil {
			ensureMainWindowOnScreen(app, win)
			win.Focus()
		}
	})

	if runtime.GOOS == "darwin" {
		app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(_ *application.ApplicationEvent) {
			revealMainWindow()
		})
		app.Event.OnApplicationEvent(events.Mac.ApplicationDidUnhide, func(_ *application.ApplicationEvent) {
			revealMainWindow()
		})
		app.Event.OnApplicationEvent(events.Mac.ApplicationDidBecomeActive, func(_ *application.ApplicationEvent) {
			if quitting.Load() || dialogOpen.Load() {
				return
			}
			win := getMainWindow()
			_, registered := app.Window.GetByName(mainWindowName)
			if hiddenByClose.Load() || win == nil || !registered || win.IsMinimised() {
				revealMainWindow()
			}
		})
		app.Event.OnApplicationEvent(events.Mac.ApplicationDidChangeScreenParameters, func(_ *application.ApplicationEvent) {
			if win := getMainWindow(); win != nil {
				ensureMainWindowOnScreen(app, win)
			}
		})
	}

	installDesktopMenu(app, getMainWindow, &hiddenByClose, revealMainWindow, requestQuit, getActiveDataDir, portableCfg)

	if err := app.Run(); err != nil {
		log.Fatalf("validex: runtime error: %v", err)
	}
}

func collectDisplayRects(app *application.App) []displayRect {
	if app == nil || app.Screen == nil {
		return nil
	}
	screens := app.Screen.GetAll()
	if len(screens) == 0 {
		return nil
	}
	rects := make([]displayRect, 0, len(screens))
	for _, s := range screens {
		if s == nil {
			continue
		}
		area := s.WorkArea
		if area.Width <= 0 || area.Height <= 0 {
			area = s.Bounds
		}
		if area.Width <= 0 || area.Height <= 0 {
			continue
		}
		rects = append(rects, displayRect{
			X:      area.X,
			Y:      area.Y,
			Width:  area.Width,
			Height: area.Height,
		})
	}
	return rects
}

func primaryDisplayRect(app *application.App) displayRect {
	if app == nil || app.Screen == nil {
		return displayRect{}
	}
	primary := app.Screen.GetPrimary()
	if primary == nil {
		return displayRect{}
	}
	area := primary.WorkArea
	if area.Width <= 0 || area.Height <= 0 {
		area = primary.Bounds
	}
	return displayRect{
		X:      area.X,
		Y:      area.Y,
		Width:  area.Width,
		Height: area.Height,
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

func installDesktopMenu(
	app *application.App,
	getMainWindow func() *application.WebviewWindow,
	hiddenByClose *atomic.Bool,
	revealMainWindow func(),
	requestQuit func(),
	getActiveDataDir func() string,
	portableCfg portableConfig,
) {
	menu := app.Menu.New()
	if runtime.GOOS == "darwin" {
		menu.AddRole(application.AppMenu)
	}

	fileMenu := menu.AddSubmenu("File")
	if runtime.GOOS == "darwin" {
		fileMenu.Add("Show Validex").OnClick(func(_ *application.Context) {
			revealMainWindow()
		})
		fileMenu.AddSeparator()
	}
	fileMenu.Add("Close Tab").SetAccelerator("CmdOrCtrl+W").OnClick(func(_ *application.Context) {
		if hiddenByClose != nil && hiddenByClose.Load() {
			return
		}
		if win := getMainWindow(); win != nil {
			win.ExecJS(`window.dispatchEvent(new CustomEvent("validex:close-active-tab"))`)
		}
	})
	fileMenu.AddSeparator()
	fileMenu.Add("Check for Updates...").OnClick(func(_ *application.Context) {
		revealMainWindow()
		if win := getMainWindow(); win != nil {
			win.ExecJS(`window.dispatchEvent(new CustomEvent("validex:check-updates"))`)
		}
	})
	fileMenu.AddSeparator()
	dataLabel := "Open Data Folder"
	if portableCfg.Portable {
		dataLabel = "Open Portable Data Folder"
	}
	fileMenu.Add(dataLabel).OnClick(func(_ *application.Context) {
		_ = openPathInOS(getActiveDataDir())
	})
	fileMenu.Add("Change Data Folder...").OnClick(func(_ *application.Context) {
		revealMainWindow()
		if win := getMainWindow(); win != nil {
			win.ExecJS(`window.dispatchEvent(new CustomEvent("validex:manage-data-folder"))`)
		}
	})
	fileMenu.AddSeparator()
	fileMenu.Add("Reload Workspace").SetAccelerator("CmdOrCtrl+Shift+R").OnClick(func(_ *application.Context) {
		revealMainWindow()
		if win := getMainWindow(); win != nil {
			win.Reload()
		}
	})
	if runtime.GOOS != "darwin" {
		fileMenu.AddSeparator()
		fileMenu.Add("Quit").SetAccelerator("CmdOrCtrl+Q").OnClick(func(_ *application.Context) {
			requestQuit()
		})
	}

	menu.AddRole(application.EditMenu)

	viewMenu := menu.AddSubmenu("View")
	viewMenu.Add("Zoom In").SetAccelerator("CmdOrCtrl+=").OnClick(func(_ *application.Context) {
		if win := getMainWindow(); win != nil {
			win.ZoomIn()
		}
	})
	viewMenu.Add("Zoom Out").SetAccelerator("CmdOrCtrl+-").OnClick(func(_ *application.Context) {
		if win := getMainWindow(); win != nil {
			win.ZoomOut()
		}
	})
	viewMenu.Add("Reset Zoom").SetAccelerator("CmdOrCtrl+0").OnClick(func(_ *application.Context) {
		if win := getMainWindow(); win != nil {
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
