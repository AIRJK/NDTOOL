package ncm

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"git.taurusxin.com/taurusxin/ncmdump-go/ncmcrypt"
	"git.taurusxin.com/taurusxin/ncmdump-go/utils"
	"os"
	"path/filepath"
	"testing"
)

func TestMalformedInputNeverPanics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.ncm")
	for size := 0; size < 512; size++ {
		data := make([]byte, size)
		_, _ = rand.Read(data)
		if size >= 8 {
			copy(data, []byte("CTENFDAM"))
		}
		if size >= 14 && size%2 == 0 {
			binary.LittleEndian.PutUint32(data[10:14], uint32(size%64))
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		decoder, err := ncmcrypt.NewNeteaseCloudMusic(path)
		if err == nil {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			_, _ = decoder.DumpWithOptions(ncmcrypt.DumpOptions{Context: ctx, TargetDir: dir})
			if err = decoder.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("input handle leaked: %v", err)
	}
}
func TestAESRejectsTruncationAndPadding(t *testing.T) {
	for size := 0; size < 70; size++ {
		if _, err := utils.AesEcbDecrypt([]byte("hzHRAmso5kInbaxW"), make([]byte, size)); err == nil {
			t.Fatalf("accepted malformed AES length %d", size)
		}
	}
}
