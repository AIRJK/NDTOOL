package platform

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
)

func Open(path string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("无法打开目标：%w", err)
	}
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err = windows.ShellExecute(0, verb, target, nil, nil, 1); err != nil {
		return fmt.Errorf("系统无法打开目标：%w", err)
	}
	return nil
}
func Alert(message string) {
	title, _ := windows.UTF16PtrFromString("NDTOOL")
	body, _ := windows.UTF16PtrFromString(message)
	_, _ = windows.MessageBox(0, body, title, windows.MB_OK|windows.MB_ICONERROR)
}
