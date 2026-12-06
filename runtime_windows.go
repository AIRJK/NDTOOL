package main

import (
	"golang.org/x/sys/windows/registry"
	"ndtool/backend/platform"
	"os"
	"path/filepath"
)

func checkRuntime() bool {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, access := range []uint32{registry.QUERY_VALUE | registry.ENUMERATE_SUB_KEYS | registry.WOW64_32KEY, registry.QUERY_VALUE | registry.ENUMERATE_SUB_KEYS | registry.WOW64_64KEY} {
			key, err := registry.OpenKey(root, `SOFTWARE\Microsoft\EdgeUpdate\Clients`, access)
			if err != nil {
				continue
			}
			names, _ := key.ReadSubKeyNames(-1)
			for _, name := range names {
				client, err := registry.OpenKey(key, name, registry.QUERY_VALUE)
				if err != nil {
					continue
				}
				display, _, _ := client.GetStringValue("name")
				version, _, _ := client.GetStringValue("pv")
				_ = client.Close()
				if display == "Microsoft Edge WebView2 Runtime" && version != "" && version != "0.0.0.0" {
					_ = key.Close()
					return true
				}
			}
			_ = key.Close()
		}
	}
	// Per-user installs can be registered differently; also check the runtime binary.
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		matches, _ := filepath.Glob(filepath.Join(base, "Microsoft", "EdgeWebView", "Application", "*", "msedgewebview2.exe"))
		if len(matches) > 0 {
			return true
		}
	}
	platform.Alert("缺少 Microsoft Edge WebView2 运行时。\n请安装微软官方 WebView2 Evergreen Runtime 后重新启动 NDTOOL。\n安装地址：https://developer.microsoft.com/microsoft-edge/webview2/")
	return false
}
