//go:build ndtool_test

package ncmcrypt

// This test-only writer wraps locally synthesised audio in NCM. It reuses the
// upstream key schedule/XOR (XOR is symmetric); it is excluded from the app.
import (
	"bytes"
	"crypto/aes"
	"encoding/base64"
	"encoding/binary"
	"io"
	"os"
)

func WriteTestFixture(path, audioPath string, metadata, cover []byte, brokenMeta bool) (err error) {
	in, err := os.Open(audioPath)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if e := out.Close(); err == nil {
			err = e
		}
	}()
	key := []byte("ndtool-synthetic-audio-test-key")
	encrypt := func(key, data []byte) []byte {
		block, _ := aes.NewCipher(key)
		pad := aes.BlockSize - len(data)%aes.BlockSize
		data = append(append([]byte{}, data...), bytes.Repeat([]byte{byte(pad)}, pad)...)
		dst := make([]byte, len(data))
		for i := 0; i < len(data); i += aes.BlockSize {
			block.Encrypt(dst[i:i+aes.BlockSize], data[i:i+aes.BlockSize])
		}
		return dst
	}
	kd := encrypt([]byte("hzHRAmso5kInbaxW"), append([]byte("neteasecloudmusic"), key...))
	for i := range kd {
		kd[i] ^= 0x64
	}
	var md []byte
	if len(metadata) > 0 {
		encrypted := encrypt([]byte{0x23, 0x31, 0x34, 0x6c, 0x6a, 0x6b, 0x5f, 0x21, 0x5c, 0x5d, 0x26, 0x30, 0x55, 0x3c, 0x27, 0x28}, append([]byte("music:"), metadata...))
		md = []byte("163 key(Don't modify):")
		md = append(md, []byte(base64.StdEncoding.EncodeToString(encrypted))...)
	}
	if brokenMeta {
		md = []byte("bad")
	}
	for i := range md {
		md[i] ^= 0x63
	}
	var header bytes.Buffer
	header.WriteString("CTENFDAM")
	header.Write([]byte{0, 0})
	_ = binary.Write(&header, binary.LittleEndian, uint32(len(kd)))
	header.Write(kd)
	_ = binary.Write(&header, binary.LittleEndian, uint32(len(md)))
	header.Write(md)
	header.Write(make([]byte, 5))
	_ = binary.Write(&header, binary.LittleEndian, uint32(len(cover)))
	_ = binary.Write(&header, binary.LittleEndian, uint32(len(cover)))
	header.Write(cover)
	if err = writeAll(out, header.Bytes()); err != nil {
		return err
	}
	ncm := &NeteaseCloudMusic{}
	ncm.buildKeyBox(key, len(key))
	buf := make([]byte, 32768)
	for {
		n, e := io.ReadFull(in, buf)
		if n > 0 {
			ncm.cryptBlock(buf[:n])
			if err = writeAll(out, buf[:n]); err != nil {
				return err
			}
		}
		if e == io.EOF || e == io.ErrUnexpectedEOF {
			break
		}
		if e != nil {
			return e
		}
	}
	return out.Sync()
}
