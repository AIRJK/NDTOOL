//go:build !windows

package file

import "os"

func moveNoReplace(source, target string) error {
	if err := os.Link(source, target); err != nil {
		return err
	}
	_ = os.Remove(source)
	return nil
}
