package main

import (
	"embed"
	"fmt"
	"log"
	goruntime "runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed all:frontend/dist
var assets embed.FS

func buildAppMenu(app *App, goos string) *menu.Menu {
	m := menu.NewMenu()

	if goos == "darwin" {
		appSub := m.AddSubmenu(AppName)
		appSub.AddText("About "+AppName, nil, func(_ *menu.CallbackData) {
			app.emitOpenAbout()
		})
		appSub.AddSeparator()
		appSub.AddText("Hide "+AppName, keys.CmdOrCtrl("h"), func(_ *menu.CallbackData) {
			app.hideApp()
		})
		appSub.AddSeparator()
		appSub.AddText("Quit "+AppName, keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
			app.quitApp()
		})

		m.Append(menu.EditMenu())
		m.Append(menu.WindowMenu())
	} else {
		fileSub := m.AddSubmenu("File")
		fileSub.AddText("Quit", keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
			app.quitApp()
		})
	}

	helpSub := m.AddSubmenu("Help")
	helpSub.AddText("About "+AppName, nil, func(_ *menu.CallbackData) {
		app.emitOpenAbout()
	})
	helpSub.AddSeparator()
	helpSub.AddText("GitHub Repository", nil, func(_ *menu.CallbackData) {
		_ = app.OpenExternalURL(RepoURL)
	})
	helpSub.AddText("Appreciate the Developer", nil, func(_ *menu.CallbackData) {
		_ = app.OpenExternalURL(AppreciateURL)
	})

	return m
}

func main() {
	app := NewApp()
	info := app.GetAppInfo()

	err := wails.Run(&options.App{
		Title:     AppName,
		Width:     980,
		Height:    760,
		MinWidth:  780,
		MinHeight: 620,
		Menu:      buildAppMenu(app, goruntime.GOOS),
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 255, G: 255, B: 255, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind: []any{
			app,
		},
		Mac: &mac.Options{
			TitleBar: mac.TitleBarDefault(),
			About: &mac.AboutInfo{
				Title: AppName,
				Message: fmt.Sprintf(
					"Version %s — Free & open-source (%s).\nLocal-first social media marketing intelligence.\nYour credentials and data never leave your device.\n\nGitHub: %s\nAppreciate: %s",
					info.Version,
					info.License,
					info.RepoURL,
					info.AppreciateURL,
				),
			},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
