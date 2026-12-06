// Based on taurusxin/ncmdump-go v1.7.5 (MIT). See ../LOCAL_CHANGES.md.
package ncmcrypt

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"git.taurusxin.com/taurusxin/ncmdump-go/utils"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type NcmFormat = string

const (
	Mp3  NcmFormat = "mp3"
	Flac NcmFormat = "flac"
)
const maxMetadata = 16 << 20
const maxCover = 16 << 20

type NeteaseCloudMusic struct {
	sCoreKey      [17]byte
	sModifyKey    [17]byte
	mPng          [8]byte
	mFilePath     string
	mDumpFilePath string
	mFormat       NcmFormat
	mImageData    []byte
	mFileStream   *os.File
	mKeyBox       [256]byte
	mMetadata     *NeteaseClousMusicMetadata
	mAlbumPicUrl  string
	audioOffset   int64
	fileSize      int64
	warnings      []string
}

// Original upstream key scheduling, unchanged.
func (ncm *NeteaseCloudMusic) buildKeyBox(key []byte, keyLen int) {
	for i := 0; i < 256; i++ {
		ncm.mKeyBox[i] = byte(i)
	}
	var swap uint8 = 0
	var c uint8 = 0
	var lastByte uint8 = 0
	var keyOffset uint8 = 0
	for i := 0; i < 256; i++ {
		swap = ncm.mKeyBox[i]
		c = (swap + lastByte + key[keyOffset]) & 0xff
		keyOffset++
		if int(keyOffset) >= keyLen {
			keyOffset = 0
		}
		ncm.mKeyBox[i] = ncm.mKeyBox[c]
		ncm.mKeyBox[c] = swap
		lastByte = c
	}
}

func (ncm *NeteaseCloudMusic) mimeType() string {
	if bytes.HasPrefix(ncm.mImageData, ncm.mPng[:]) {
		return "image/png"
	}
	return "image/jpeg"
}
func (ncm *NeteaseCloudMusic) Close() error {
	if ncm.mFileStream == nil {
		return nil
	}
	err := ncm.mFileStream.Close()
	ncm.mFileStream = nil
	return err
}
func (ncm *NeteaseCloudMusic) Warnings() []string { return append([]string(nil), ncm.warnings...) }

type DumpOptions struct {
	Context   context.Context
	TargetDir string
	Progress  func(processed, total int64)
}
type DumpResult struct {
	OutputPath string
	Format     string
}

func (ncm *NeteaseCloudMusic) Dump(targetDir string) (bool, error) {
	_, err := ncm.DumpWithOptions(DumpOptions{TargetDir: targetDir})
	return err == nil, err
}
func (ncm *NeteaseCloudMusic) DumpWithOptions(options DumpOptions) (result *DumpResult, err error) {
	ctx := options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if ncm.mFileStream == nil {
		return nil, fmt.Errorf("NCM 文件已关闭")
	}
	if _, err = ncm.mFileStream.Seek(ncm.audioOffset, io.SeekStart); err != nil {
		return nil, err
	}
	total := ncm.fileSize - ncm.audioOffset
	if total <= 0 {
		return nil, fmt.Errorf("NCM 文件缺少音频数据")
	}
	var out *os.File
	defer func() {
		if out != nil {
			if closeErr := out.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				_ = os.Remove(ncm.mDumpFilePath)
			}
		}
	}()
	buffer := make([]byte, 0x8000)
	var processed int64
	for processed < total {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		n, readErr := io.ReadFull(ncm.mFileStream, buffer[:min(int64(len(buffer)), total-processed)])
		if readErr != nil {
			return nil, fmt.Errorf("音频数据截断：%w", readErr)
		}
		ncm.cryptBlock(buffer[:n])
		if out == nil {
			switch {
			case n >= 4 && bytes.Equal(buffer[:4], []byte("fLaC")):
				ncm.mFormat = Flac
			case n >= 3 && bytes.Equal(buffer[:3], []byte("ID3")):
				ncm.mFormat = Mp3
			case n >= 4 && buffer[0] == 0xff && buffer[1]&0xe0 == 0xe0 && buffer[1]&6 == 2 && buffer[1]&0x18 != 8 && buffer[2]&0xf0 != 0xf0 && buffer[2]&0x0c != 0x0c:
				ncm.mFormat = Mp3
			default:
				return nil, fmt.Errorf("解密结果不是受支持的 MP3 或 FLAC 音频")
			}
			dir := options.TargetDir
			if dir == "" {
				dir = filepath.Dir(ncm.mFilePath)
			}
			name := strings.TrimSuffix(filepath.Base(ncm.mFilePath), filepath.Ext(ncm.mFilePath)) + "." + ncm.mFormat
			ncm.mDumpFilePath = filepath.Join(dir, name)
			out, err = os.OpenFile(ncm.mDumpFilePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return nil, fmt.Errorf("无法创建解密临时文件：%w", err)
			}
		}
		written, writeErr := out.Write(buffer[:n])
		if writeErr != nil {
			return nil, fmt.Errorf("写入音频失败：%w", writeErr)
		}
		if written != n {
			return nil, io.ErrShortWrite
		}
		processed += int64(n)
		if options.Progress != nil {
			options.Progress(processed, total)
		}
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = out.Sync(); err != nil {
		return nil, err
	}
	return &DumpResult{OutputPath: ncm.mDumpFilePath, Format: ncm.mFormat}, nil
}

func (ncm *NeteaseCloudMusic) GetDumpFilePath() string {
	path, err := filepath.Abs(ncm.mDumpFilePath)
	if err != nil {
		return ncm.mDumpFilePath
	}
	return path
}

func NewNeteaseCloudMusic(filePath string) (ncm *NeteaseCloudMusic, err error) {
	ncm = &NeteaseCloudMusic{
		sCoreKey:   [17]byte{0x68, 0x7A, 0x48, 0x52, 0x41, 0x6D, 0x73, 0x6F, 0x35, 0x6B, 0x49, 0x6E, 0x62, 0x61, 0x78, 0x57, 0},
		sModifyKey: [17]byte{0x23, 0x31, 0x34, 0x6c, 0x6a, 0x6b, 0x5f, 0x21, 0x5c, 0x5d, 0x26, 0x30, 0x55, 0x3c, 0x27, 0x28, 0},
		mPng:       [8]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}, mFilePath: filePath,
	}
	if ncm.mFileStream, err = os.Open(filePath); err != nil {
		return nil, fmt.Errorf("无法读取 NCM 文件：%w", err)
	}
	defer func(opened *NeteaseCloudMusic) {
		if err != nil {
			_ = opened.Close()
		}
	}(ncm)
	info, err := ncm.mFileStream.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("输入不是普通文件")
	}
	ncm.fileSize = info.Size()
	header := make([]byte, 10)
	if _, err = io.ReadFull(ncm.mFileStream, header); err != nil {
		return nil, fmt.Errorf("NCM 文件为空或头部截断：%w", err)
	}
	if string(header[:8]) != "CTENFDAM" {
		return nil, fmt.Errorf("文件不是有效的 NCM 格式")
	}
	keyLen, err := ncm.readLength()
	if err != nil {
		return nil, err
	}
	if keyLen < 16 || keyLen > 4096 {
		return nil, fmt.Errorf("NCM 密钥长度异常")
	}
	keydata := make([]byte, keyLen)
	if _, err = io.ReadFull(ncm.mFileStream, keydata); err != nil {
		return nil, fmt.Errorf("NCM 密钥数据截断：%w", err)
	}
	for i := range keydata {
		keydata[i] ^= 0x64
	}
	mKeyData, err := utils.AesEcbDecrypt(ncm.sCoreKey[:16], keydata)
	if err != nil {
		return nil, fmt.Errorf("NCM 密钥解密失败：%w", err)
	}
	if len(mKeyData) <= 17 || !bytes.HasPrefix(mKeyData, []byte("neteasecloudmusic")) {
		return nil, fmt.Errorf("NCM 密钥内容异常")
	}
	ncm.buildKeyBox(mKeyData[17:], len(mKeyData)-17)
	metadataLen, err := ncm.readLength()
	if err != nil {
		return nil, err
	}
	if metadataLen > maxMetadata {
		return nil, fmt.Errorf("NCM 元数据超出安全上限")
	}
	if metadataLen > 0 {
		data := make([]byte, metadataLen)
		if _, err = io.ReadFull(ncm.mFileStream, data); err != nil {
			return nil, fmt.Errorf("NCM 元数据截断：%w", err)
		}
		if metaErr := ncm.parseMetadata(data); metaErr != nil {
			ncm.warnings = append(ncm.warnings, metaErr.Error())
		}
	}
	gap := make([]byte, 5)
	if _, err = io.ReadFull(ncm.mFileStream, gap); err != nil {
		return nil, fmt.Errorf("NCM 封面头截断：%w", err)
	}
	frameLen, err := ncm.readLength()
	if err != nil {
		return nil, err
	}
	imageLen, err := ncm.readLength()
	if err != nil {
		return nil, err
	}
	position, err := ncm.mFileStream.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, err
	}
	if int64(frameLen) >= ncm.fileSize-position {
		return nil, fmt.Errorf("NCM 封面区间越界或缺少音频")
	}
	if imageLen > frameLen || imageLen > maxCover {
		ncm.warnings = append(ncm.warnings, "封面长度异常，已跳过封面")
	} else if imageLen > 0 {
		ncm.mImageData = make([]byte, imageLen)
		if _, err = io.ReadFull(ncm.mFileStream, ncm.mImageData); err != nil {
			return nil, err
		}
		if !validImage(ncm.mImageData) {
			ncm.mImageData = nil
			ncm.warnings = append(ncm.warnings, "封面图片损坏，已跳过封面")
		}
	}
	ncm.audioOffset = position + int64(frameLen)
	if _, err = ncm.mFileStream.Seek(ncm.audioOffset, io.SeekStart); err != nil {
		return nil, err
	}
	return ncm, nil
}

func (ncm *NeteaseCloudMusic) readLength() (uint32, error) {
	var data [4]byte
	if _, err := io.ReadFull(ncm.mFileStream, data[:]); err != nil {
		return 0, fmt.Errorf("NCM 长度字段截断：%w", err)
	}
	return binary.LittleEndian.Uint32(data[:]), nil
}
func (ncm *NeteaseCloudMusic) parseMetadata(data []byte) error {
	for i := range data {
		data[i] ^= 0x63
	}
	if len(data) <= 22 {
		return fmt.Errorf("元数据头损坏，保留音频")
	}
	decoded, err := base64.StdEncoding.DecodeString(string(data[22:]))
	if err != nil {
		return fmt.Errorf("元数据编码损坏，保留音频")
	}
	plain, err := utils.AesEcbDecrypt(ncm.sModifyKey[:16], decoded)
	if err != nil {
		return fmt.Errorf("元数据无法解密，保留音频")
	}
	if len(plain) < 6 || string(plain[:6]) != "music:" {
		return fmt.Errorf("元数据类型无法识别，保留音频")
	}
	meta := string(plain[6:])
	ncm.mMetadata = NewNeteaseCloudMusicMetadata(meta)
	ncm.mAlbumPicUrl = GetAlbumPicUrl(meta)
	if ncm.mMetadata == nil {
		return fmt.Errorf("元数据 JSON 损坏，保留音频")
	}
	return nil
}
func validImage(data []byte) bool {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 25_000_000 {
		return false
	}
	_, _, err = image.Decode(bytes.NewReader(data))
	return err == nil
}

// Original upstream audio XOR, unchanged. Each full block is 32768 bytes.
func (ncm *NeteaseCloudMusic) cryptBlock(buffer []byte) {
	for i := range buffer {
		j := (i + 1) & 0xff
		buffer[i] ^= ncm.mKeyBox[(ncm.mKeyBox[j]+ncm.mKeyBox[(int(ncm.mKeyBox[j])+j)&0xff])&0xff]
	}
}
