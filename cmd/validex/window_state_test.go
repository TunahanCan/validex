package main

import "testing"

func TestWindowStateRoundTripAndClamping(t *testing.T) {
	dir := t.TempDir()

	initial := loadWindowState(dir)
	if initial.Width != defaultWindowWidth || initial.Height != defaultWindowHeight {
		t.Fatalf("unexpected default window state: %+v", initial)
	}

	if err := saveWindowState(dir, windowState{
		Width:       1100,
		Height:      720,
		X:           120,
		Y:           80,
		HasPosition: true,
		Maximized:   false,
	}); err != nil {
		t.Fatalf("saveWindowState failed: %v", err)
	}

	loaded := loadWindowState(dir)
	if loaded.Width != 1100 || loaded.Height != 720 || !loaded.HasPosition || loaded.X != 120 || loaded.Y != 80 {
		t.Fatalf("unexpected loaded state: %+v", loaded)
	}

	clamped := clampWindowState(windowState{
		Width:       200,
		Height:      9000,
		X:           -9999,
		Y:           50,
		HasPosition: true,
	})
	if clamped.Width != defaultWindowWidth || clamped.Height != maxWindowHeight || clamped.HasPosition {
		t.Fatalf("unexpected clamped state: %+v", clamped)
	}
}

func TestShouldPersistWindowState(t *testing.T) {
	if !shouldPersistWindowState(1240, 800, false, false, false) {
		t.Fatalf("expected normal window state to be persisted")
	}
	if shouldPersistWindowState(1240, 800, true, false, false) {
		t.Fatalf("must not persist minimized window state")
	}
	if shouldPersistWindowState(1240, 800, false, true, false) {
		t.Fatalf("must not persist fullscreen window state")
	}
	if shouldPersistWindowState(1240, 800, false, false, true) {
		t.Fatalf("must not persist hidden window state")
	}
	if shouldPersistWindowState(200, 150, false, false, false) {
		t.Fatalf("must not persist sub-minimum window state")
	}
}

func TestIsWindowVisibleOnScreens(t *testing.T) {
	laptop := displayRect{X: 0, Y: 25, Width: 1512, Height: 957}
	external := displayRect{X: 1512, Y: 0, Width: 2560, Height: 1440}

	// Normal centered window on laptop screen.
	if !isWindowVisibleOnScreens(120, 80, 1240, 800, []displayRect{laptop}) {
		t.Fatalf("expected centered window on laptop to be visible")
	}

	// Window was left on an external monitor that is now unplugged.
	if isWindowVisibleOnScreens(1800, 120, 1240, 800, []displayRect{laptop}) {
		t.Fatalf("expected window from unplugged right monitor to be off-screen")
	}

	// Same window IS visible while external monitor is connected.
	if !isWindowVisibleOnScreens(1800, 120, 1240, 800, []displayRect{laptop, external}) {
		t.Fatalf("expected window on connected external monitor to be visible")
	}

	// Window pushed completely to the left of primary screen (unplugged left monitor).
	if isWindowVisibleOnScreens(-1600, 100, 1240, 800, []displayRect{laptop}) {
		t.Fatalf("expected window from unplugged left monitor to be off-screen")
	}

	// Titlebar pushed completely above the top of the screen (unreachable).
	if isWindowVisibleOnScreens(120, -120, 1240, 800, []displayRect{laptop}) {
		t.Fatalf("expected window with unreachable titlebar to be treated as off-screen")
	}

	// Empty screen slice must not falsely override coordinates before OS screens load.
	if !isWindowVisibleOnScreens(1800, 120, 1240, 800, nil) {
		t.Fatalf("expected empty screen list to preserve existing position")
	}
}

func TestFitSizeToScreen(t *testing.T) {
	w, h, changed := fitSizeToScreen(2400, 1400, displayRect{X: 0, Y: 25, Width: 1440, Height: 875})
	if !changed || w != 1440 || h != 875 {
		t.Fatalf("expected oversized window to shrink to 1440x875, got %dx%d (changed=%v)", w, h, changed)
	}
	w, h, changed = fitSizeToScreen(1200, 760, displayRect{X: 0, Y: 25, Width: 1440, Height: 875})
	if changed || w != 1200 || h != 760 {
		t.Fatalf("expected fitting window to remain unchanged, got %dx%d (changed=%v)", w, h, changed)
	}
}
