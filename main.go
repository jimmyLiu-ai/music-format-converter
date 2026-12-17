package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--check-audio" {
		if err := checkAudio(os.Args[2]); err != nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--ncm-worker" {
		if err := extractNCM(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// 固定首版的 WebView2 配置目录，改名后仍可读取原来的保存位置。
	settings, err := os.UserConfigDir()
	if err != nil {
		panic(err)
	}
	app := &App{}
	err = wails.Run(&options.App{
		Title: "音乐格式转换", Width: 988, Height: 736, MinWidth: 770, MinHeight: 590,
		Frameless: true, BackgroundColour: options.NewRGB(24, 24, 30),
		AssetServer: &assetserver.Options{Assets: assets},
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true},
		Windows:     &windows.Options{WebviewUserDataPath: filepath.Join(settings, "YinYu.exe")},
		OnStartup:   func(ctx context.Context) { app.ctx = ctx },
		OnBeforeClose: func(ctx context.Context) bool {
			if app.active.Load() {
				runtime.EventsEmit(ctx, "busy")
				return true
			}
			return false
		},
		Bind: []interface{}{app},
	})
	if err != nil {
		panic(err)
	}
}
