package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	defaultWindowWidth  = 1240
	defaultWindowHeight = 800
	minWindowWidth      = 860
	minWindowHeight     = 580
	maxWindowWidth      = 4096
	maxWindowHeight     = 2560
	windowStateFileName = "window-state.json"
)

type displayRect struct {
	X      int
	Y      int
	Width  int
	Height int
}

type windowState struct {
	Width       int  `json:"width"`
	Height      int  `json:"height"`
	X           int  `json:"x,omitempty"`
	Y           int  `json:"y,omitempty"`
	HasPosition bool `json:"hasPosition,omitempty"`
	Maximized   bool `json:"maximized,omitempty"`
}

func defaultWindowState() windowState {
	return windowState{
		Width:  defaultWindowWidth,
		Height: defaultWindowHeight,
	}
}

func shouldPersistWindowState(width, height int, minimized, fullscreen, hidden bool) bool {
	if minimized || fullscreen || hidden {
		return false
	}
	return width >= minWindowWidth && height >= minWindowHeight
}

func overlap1D(aStart, aLen, bStart, bLen int) int {
	if aLen <= 0 || bLen <= 0 {
		return 0
	}
	start := aStart
	if bStart > start {
		start = bStart
	}
	end := aStart + aLen
	if bEnd := bStart + bLen; bEnd < end {
		end = bEnd
	}
	if end <= start {
		return 0
	}
	return end - start
}

// isWindowVisibleOnScreens checks whether the window has enough visible body
// and grabbable titlebar strip on at least one connected display.
func isWindowVisibleOnScreens(x, y, width, height int, screens []displayRect) bool {
	if len(screens) == 0 {
		return true
	}
	if width <= 0 || height <= 0 {
		return false
	}
	minVisibleW := 160
	if halfW := width / 2; halfW < minVisibleW {
		minVisibleW = halfW
	}
	minVisibleH := 120
	if halfH := height / 2; halfH < minVisibleH {
		minVisibleH = halfH
	}
	titleStripH := 64
	if height < titleStripH {
		titleStripH = height
	}
	minTitleOverlap := 24
	if titleStripH < minTitleOverlap {
		minTitleOverlap = titleStripH
	}

	for _, s := range screens {
		if s.Width <= 0 || s.Height <= 0 {
			continue
		}
		if overlap1D(x, width, s.X, s.Width) >= minVisibleW &&
			overlap1D(y, height, s.Y, s.Height) >= minVisibleH &&
			overlap1D(y, titleStripH, s.Y, s.Height) >= minTitleOverlap {
			return true
		}
	}
	return false
}

// fitSizeToScreen trims a window size down so it never exceeds a smaller primary
// monitor work area while preserving the minimum usable dimensions when possible.
func fitSizeToScreen(width, height int, screen displayRect) (int, int, bool) {
	if screen.Width <= 0 || screen.Height <= 0 {
		return width, height, false
	}
	newW, newH := width, height
	if newW > screen.Width {
		newW = screen.Width
	}
	if newH > screen.Height {
		newH = screen.Height
	}
	return newW, newH, newW != width || newH != height
}

func clampWindowState(state windowState) windowState {
	if state.Width < minWindowWidth {
		state.Width = defaultWindowWidth
	}
	if state.Width > maxWindowWidth {
		state.Width = maxWindowWidth
	}
	if state.Height < minWindowHeight {
		state.Height = defaultWindowHeight
	}
	if state.Height > maxWindowHeight {
		state.Height = maxWindowHeight
	}
	if state.HasPosition {
		if state.X < -2000 || state.X > 8000 || state.Y < -2000 || state.Y > 8000 {
			state.HasPosition = false
			state.X = 0
			state.Y = 0
		}
	}
	return state
}

func loadWindowState(dataDir string) windowState {
	if dataDir == "" {
		return defaultWindowState()
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, windowStateFileName))
	if err != nil {
		return defaultWindowState()
	}
	var parsed windowState
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return defaultWindowState()
	}
	return clampWindowState(parsed)
}

func saveWindowState(dataDir string, state windowState) error {
	if dataDir == "" {
		return nil
	}
	state = clampWindowState(state)
	payload, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	target := filepath.Join(dataDir, windowStateFileName)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}
