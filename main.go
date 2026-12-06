package main

import (
	"embed"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"log"
	appservice "ndtool/backend/app"
	"ndtool/backend/config"
	"ndtool/backend/platform"
	"os"
	"path/filepath"
	"sync/atomic"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed NDTOOL.png
var icon []byte

func main() {
	if !checkRuntime() {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		platform.Alert("无法定位程序目录：" + err.Error())
		return
	}
	service := appservice.New(filepath.Dir(exe))
	var windowRef atomic.Pointer[application.WebviewWindow]
	a := application.New(application.Options{Name: "NDTOOL", Description: "本地 NCM 音频格式转换工具", Icon: icon, Services: []application.Service{application.NewService(service)}, Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)}, SingleInstance: &application.SingleInstanceOptions{UniqueID: "com.ndtool.app", OnSecondInstanceLaunch: func(application.SecondInstanceData) {
		if w := windowRef.Load(); w != nil {
			w.Show()
			w.Focus()
		}
	}}, Windows: application.WindowsOptions{WebviewUserDataPath: filepath.Join(config.LocalDir(), "WebView2"), AdditionalBrowserArgs: debugBrowserArgs()}})
	w := a.Window.NewWithOptions(application.WebviewWindowOptions{Title: "NDTOOL · 音频格式转换工具", Name: "main", Width: 640, Height: 520, MinWidth: 560, MinHeight: 440, Frameless: true, BackgroundColour: application.NewRGB(247, 249, 252), URL: "/"})
	windowRef.Store(w)
	service.Attach(a, w)
	a.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(_ *application.ApplicationEvent) {
		if screen := a.Screen.GetPrimary(); screen != nil {
			width := min(640, screen.WorkArea.Width-24)
			height := min(520, screen.WorkArea.Height-24)
			w.SetMinSize(min(560, width), min(440, height))
			w.SetSize(width, height)
		}
		w.Center()
	})
	if err = a.Run(); err != nil {
		log.Print(err)
		platform.Alert("程序启动失败：" + err.Error())
	}
}
