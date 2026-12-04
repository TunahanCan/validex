package main

import (
	"embed"
	"io/fs"
)

//go:embed all:frontend/dist
var embeddedFrontendDist embed.FS

//go:embed frontend/public/appicon.png
var embeddedAppIcon []byte

func frontendDistFS() (fs.FS, error) {
	return fs.Sub(embeddedFrontendDist, "frontend/dist")
}
