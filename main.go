package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/voilelab/lunaria/internal/desktop"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	configDir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	var app *application.App
	service := desktop.New(desktop.Options{
		ConfigDir: filepath.Join(configDir, "Lunaria"),
		VaultPath: os.Getenv("LUNARIA_VAULT"), // 測試用
		PickFolder: func(title, button string, _ bool) (string, error) {
			if p := os.Getenv("LUNARIA_PICK_FOLDER"); p != "" { // 測試用，server 模式沒有對話框
				return p, nil
			}
			return app.Dialog.OpenFile().
				CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).
				SetTitle(title).SetMessage(title).SetButtonText(button).
				PromptForSingleSelection()
		},
		PickImages: func(title string) ([]string, error) {
			return app.Dialog.OpenFile().
				CanChooseFiles(true).SetTitle(title).SetMessage(title).SetButtonText("加入").
				AddFilter("圖片", "*.png;*.jpg;*.jpeg;*.webp;*.gif").
				PromptForMultipleSelection()
		},
		PickArchive: func(title string) (string, []byte, error) {
			p, err := app.Dialog.OpenFile().
				CanChooseFiles(true).SetTitle(title).SetMessage(title).SetButtonText("選擇").
				AddFilter("ZIP、tar.gz", "*.zip;*.tar.gz;*.tgz").
				PromptForSingleSelection()
			if err != nil || p == "" {
				return "", nil, err
			}
			data, err := os.ReadFile(p)
			return filepath.Base(p), data, err
		},
	})
	app = application.New(application.Options{
		Name:        "Lunaria",
		Description: "月相塔羅",
		Services: []application.Service{
			application.NewServiceWithOptions(service, application.ServiceOptions{Route: "/vault"}),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:    application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Lunaria", Width: 1240, Height: 820, MinWidth: 760, MinHeight: 560,
		BackgroundColour: application.NewRGB(247, 243, 234),
		URL:              "/",
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
