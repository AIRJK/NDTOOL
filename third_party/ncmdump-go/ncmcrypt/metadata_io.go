package ncmcrypt

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"github.com/bogem/id3v2/v2"
	"github.com/go-flac/flacpicture"
	"github.com/go-flac/flacvorbis"
	"github.com/go-flac/go-flac"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func (ncm *NeteaseCloudMusic) FixMetadata(remote bool) (bool, error) {
	return ncm.FixMetadataTo(ncm.mDumpFilePath, remote)
}
func (ncm *NeteaseCloudMusic) FixMetadataTo(path string, remote bool) (bool, error) {
	return ncm.FixMetadataToContext(context.Background(), path, remote)
}

// Metadata is bounded in memory; the audio is always streamed, with cancellation.
// Callers should pass an independent working copy, never the pristine dump.
func (ncm *NeteaseCloudMusic) FixMetadataToContext(ctx context.Context, path string, remote bool) (ok bool, err error) {
	defer func() {
		if v := recover(); v != nil {
			ok = false
			err = fmt.Errorf("元数据解析异常：%v", v)
		}
	}()
	if err = ctx.Err(); err != nil {
		return false, err
	}
	if remote && len(ncm.mImageData) == 0 && ncm.mAlbumPicUrl != "" {
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, ncm.mAlbumPicUrl, nil)
		if e != nil {
			return false, e
		}
		resp, e := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if e != nil {
			return false, e
		}
		data, e := io.ReadAll(io.LimitReader(resp.Body, maxCover+1))
		closeErr := resp.Body.Close()
		if e != nil {
			return false, e
		}
		if closeErr != nil {
			return false, closeErr
		}
		if resp.StatusCode != http.StatusOK || len(data) > maxCover || !validImage(data) {
			return false, fmt.Errorf("封面下载结果无效")
		}
		ncm.mImageData = data
	}
	if ncm.mMetadata == nil && len(ncm.mImageData) == 0 {
		return true, nil
	}
	in, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(path), ".metadata-")
	if err != nil {
		return false, err
	}
	temp := out.Name()
	defer func() { _ = out.Close(); _ = os.Remove(temp) }()
	switch ncm.mFormat {
	case Mp3:
		err = ncm.writeMP3Tags(in, out)
	case Flac:
		err = ncm.writeFLACTags(in, out)
	default:
		return false, fmt.Errorf("不支持的元数据格式")
	}
	if err != nil {
		return false, err
	}
	buf := make([]byte, 64<<10)
	for {
		if err = ctx.Err(); err != nil {
			return false, err
		}
		n, e := in.Read(buf)
		if n > 0 {
			if err = writeAll(out, buf[:n]); err != nil {
				return false, err
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return false, e
		}
	}
	if err = out.Sync(); err != nil {
		return false, err
	}
	if err = out.Close(); err != nil {
		return false, err
	}
	if err = in.Close(); err != nil {
		return false, err
	}
	if err = ctx.Err(); err != nil {
		return false, err
	}
	if err = os.Rename(temp, path); err != nil {
		return false, err
	}
	return true, nil
}

func writeAll(w io.Writer, b []byte) error {
	n, e := w.Write(b)
	if e == nil && n != len(b) {
		return io.ErrShortWrite
	}
	return e
}

func (ncm *NeteaseCloudMusic) writeMP3Tags(in *os.File, out io.Writer) error {
	var header [10]byte
	n, err := io.ReadFull(in, header[:])
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return err
	}
	var tag *id3v2.Tag
	var offset int64
	if n == 10 && string(header[:3]) == "ID3" {
		for _, b := range header[6:10] {
			if b&0x80 != 0 {
				return fmt.Errorf("ID3 长度字段无效")
			}
		}
		size := int(header[6])<<21 | int(header[7])<<14 | int(header[8])<<7 | int(header[9])
		if size > maxMetadata {
			return fmt.Errorf("ID3 元数据过大")
		}
		data := make([]byte, 10+size)
		copy(data, header[:])
		if _, err = io.ReadFull(in, data[10:]); err != nil {
			return err
		}
		tag, err = id3v2.ParseReader(bytes.NewReader(data), id3v2.Options{Parse: true})
		if err != nil {
			return err
		}
		offset = int64(10 + size)
		if header[3] == 4 && header[5]&0x10 != 0 {
			offset += 10
		}
	} else {
		tag = id3v2.NewEmptyTag()
		tag.SetVersion(3)
	}
	encoding := id3v2.EncodingUTF16
	if tag.Version() == 4 {
		encoding = id3v2.EncodingUTF8
	}
	tag.SetDefaultEncoding(encoding)
	if m := ncm.mMetadata; m != nil {
		if m.mName != "" {
			tag.SetTitle(m.mName)
		}
		if m.mArtist != "" {
			tag.SetArtist(m.mArtist)
		}
		if m.mAlbum != "" {
			tag.SetAlbum(m.mAlbum)
		}
	}
	if len(ncm.mImageData) > 0 {
		tag.DeleteFrames(tag.CommonID("Attached picture"))
		tag.AddAttachedPicture(id3v2.PictureFrame{Encoding: encoding, MimeType: ncm.mimeType(), PictureType: id3v2.PTFrontCover, Picture: ncm.mImageData})
	}
	if _, err = tag.WriteTo(out); err != nil {
		return err
	}
	_, err = in.Seek(offset, io.SeekStart)
	return err
}

func (ncm *NeteaseCloudMusic) writeFLACTags(in *os.File, out io.Writer) error {
	var magic [4]byte
	if _, err := io.ReadFull(in, magic[:]); err != nil {
		return err
	}
	if string(magic[:]) != "fLaC" {
		return fmt.Errorf("FLAC 头无效")
	}
	blocks := []flac.MetaDataBlock{}
	total := 0
	commentIndex := -1
	var comments *flacvorbis.MetaDataBlockVorbisComment
	for {
		var h [4]byte
		if _, err := io.ReadFull(in, h[:]); err != nil {
			return err
		}
		size := int(h[1])<<16 | int(h[2])<<8 | int(h[3])
		total += size
		if total > 32<<20 || len(blocks) > 4096 {
			return fmt.Errorf("FLAC 元数据过大")
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(in, data); err != nil {
			return err
		}
		block := flac.MetaDataBlock{Type: flac.BlockType(h[0] & 0x7f), Data: data}
		if block.Type == flac.VorbisComment {
			if err := validateVorbis(data); err != nil {
				return err
			}
			var err error
			comments, err = flacvorbis.ParseFromMetaDataBlock(block)
			if err != nil {
				return err
			}
			commentIndex = len(blocks)
		}
		if block.Type != flac.Picture || len(ncm.mImageData) == 0 {
			blocks = append(blocks, block)
		}
		if h[0]&0x80 != 0 {
			break
		}
	}
	if len(blocks) == 0 || blocks[0].Type != flac.StreamInfo {
		return fmt.Errorf("FLAC 缺少流信息")
	}
	if comments == nil {
		comments = flacvorbis.New()
	}
	if m := ncm.mMetadata; m != nil {
		for key, value := range map[string]string{flacvorbis.FIELD_TITLE: m.mName, flacvorbis.FIELD_ARTIST: m.mArtist, flacvorbis.FIELD_ALBUM: m.mAlbum} {
			if current, _ := comments.Get(key); len(current) == 0 && value != "" {
				if err := comments.Add(key, value); err != nil {
					return err
				}
			}
		}
	}
	comment := comments.Marshal()
	if commentIndex >= 0 {
		blocks[commentIndex] = comment
	} else {
		blocks = append(blocks, comment)
	}
	if len(ncm.mImageData) > 0 {
		pic, err := flacpicture.NewFromImageData(flacpicture.PictureTypeFrontCover, "", ncm.mImageData, ncm.mimeType())
		if err != nil {
			return err
		}
		blocks = append(blocks, pic.Marshal())
	}
	if err := writeAll(out, magic[:]); err != nil {
		return err
	}
	for i := range blocks {
		if len(blocks[i].Data) > 0xffffff {
			return fmt.Errorf("FLAC 元数据块过大")
		}
		if err := writeAll(out, blocks[i].Marshal(i == len(blocks)-1)); err != nil {
			return err
		}
	}
	return nil
}

// Upstream flacvorbis trusts nested counts; bound them before its allocations.
func validateVorbis(data []byte) error {
	position := 0
	read := func() (uint32, error) {
		if len(data)-position < 4 {
			return 0, fmt.Errorf("FLAC 标签长度截断")
		}
		n := binary.LittleEndian.Uint32(data[position : position+4])
		position += 4
		return n, nil
	}
	n, err := read()
	if err != nil {
		return err
	}
	if uint64(n) > uint64(len(data)-position) {
		return fmt.Errorf("FLAC 标签厂商字段越界")
	}
	position += int(n)
	count, err := read()
	if err != nil {
		return err
	}
	if count > 65536 || uint64(count) > uint64((len(data)-position)/4) {
		return fmt.Errorf("FLAC 标签数量异常")
	}
	for i := uint32(0); i < count; i++ {
		n, err = read()
		if err != nil {
			return err
		}
		if uint64(n) > uint64(len(data)-position) {
			return fmt.Errorf("FLAC 标签字段越界")
		}
		position += int(n)
	}
	return nil
}
