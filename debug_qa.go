//go:build ndtool_qa

package main

// QA-only CDP access. This file is excluded from release builds.
func debugBrowserArgs() []string { return []string{"--remote-debugging-port=9345"} }
