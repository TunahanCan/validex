package canbridge

import (
	"context"

	"validex/internal/updater"
)

// SetUpdateQuitCallback registers the application shutdown callback invoked
// after a verified update has been staged for restart.
func (b *Bridge) SetUpdateQuitCallback(fn func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.updater != nil {
		b.updater.OnQuit = fn
	}
}

// CheckForUpdates fetches release.json from the configured update feed and
// compares it against the running binary's version.
func (b *Bridge) CheckForUpdates(input updater.CheckInput) updater.CheckResult {
	ctx := b.operationContext()
	if ctx == nil {
		ctx = context.Background()
	}
	return b.updater.Check(ctx, input)
}

// InstallUpdate downloads the current platform asset, verifies its SHA-256
// digest, stages atomic replacement, and schedules a relaunch.
func (b *Bridge) InstallUpdate(input updater.InstallInput) updater.InstallResult {
	ctx := b.operationContext()
	if ctx == nil {
		ctx = context.Background()
	}
	return b.updater.Install(ctx, input)
}
