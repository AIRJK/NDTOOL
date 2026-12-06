//go:build !windows

package platform

import "fmt"

func Open(path string) error { return fmt.Errorf("此版本只支持 Windows") }
func Alert(message string)   { fmt.Println(message) }
