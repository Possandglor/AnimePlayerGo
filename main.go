package main

import (
	"context"
	"embed"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Create an instance of the app structure
	projectRoot, err := os.Getwd()
	if err != nil {
		println("Error getting current working directory:", err.Error())
		return
	}

	app := NewBackend(
		"njE40zdIoGGRYrIUIpl88wPUJVBCXE86ysfW2QCQe6c", // ClientID
		"sgaJsGFYYcRCNLdIaVKjRUwqT9Zxka7GwPYkIhuL3TY", // ClientSecret
		"http://localhost:8080/callback",             // Redirect URI
		"Possandglor_test_app",                        // User-Agent
		"",                                           // AccessToken (initially empty)
		"",                                           // RefreshToken (initially empty)
		projectRoot,                                  // Project Root
	)

	// Create application with options
	err = wails.Run(&options.App{
		Title:  "KodikPlayer",
		Width:  1024,
		Height: 768,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		OnShutdown: func(ctx context.Context) {
			fmt.Println("Application shutting down. Attempting to save anime cache...")
			if err := app.saveAnimeCache(); err != nil {
				fmt.Printf("ERROR: Failed to save anime cache during shutdown: %v\n", err)
			} else {
				fmt.Println("Anime cache successfully saved during shutdown.")
			}
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}