// Copyright 2026 师说 (edu.shishuo.tech)
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"embed"

	"edu.shishuo.tech/video-tools/internal/config"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	config.LoadDotEnv()
	app := NewApp()

	err := wails.Run(&options.App{
		Title:     appTitle(),
		Width:     1280,
		Height:    820,
		MinWidth:  1024,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 18, G: 22, B: 30, A: 1},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop: true,
		},
		OnStartup: app.startup,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
