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
