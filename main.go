// Command accountant is a portable, offline personal finance app: a Go backend
// and a React frontend in a Wails v3 window.
package main

import (
	"embed"

	"accountant/internal/app"
)

// assets is the built frontend (frontend/dist), embedded into accountant.exe.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app.Run(assets)
}
