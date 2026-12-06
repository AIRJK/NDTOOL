//go:build ndtool_test

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"git.taurusxin.com/taurusxin/ncmdump-go/ncmcrypt"
	"ndtool/backend/audio"
	"ndtool/internal/testsupport"
	"os"
	"path/filepath"
)

func main() {
	base, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	dir := filepath.Join(base, ".qa", "fixtures")
	f, err := testsupport.Generate(context.Background(), dir, audio.Bundled(base))
	if err != nil {
		panic(err)
	}
	data, _ := json.MarshalIndent(f, "", "  ")
	if err = os.WriteFile(filepath.Join(dir, "fixtures.json"), data, 0600); err != nil {
		panic(err)
	}
	if err = os.MkdirAll(filepath.Join(dir, "cancel"), 0755); err != nil {
		panic(err)
	}
	if err = ncmcrypt.WriteTestFixture(filepath.Join(dir, "cancel", "长音频.ncm"), f.LongFLAC, nil, nil, false); err != nil {
		panic(err)
	}
	fmt.Println(string(data))
}
