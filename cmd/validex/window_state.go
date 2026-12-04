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
