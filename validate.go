package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/mewkiz/flac"
)

var invalidStream = errors.New("音频数据不完整或格式不受支持，未保存")

func checkAudio(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	switch filepath.Ext(path) {
	case ".flac":
		return checkFLAC(f)
	case ".ogg":
		return checkOgg(bufio.NewReader(f))
	case ".mp3":
		return checkMP3(bufio.NewReader(f))
	}
	return invalidStream
}

func checkFLAC(reader io.Reader) error {
	s, err := flac.New(reader)
	if err != nil {
		return invalidStream
	}
	var count uint64
	for {
		frame, err := s.ParseNext()
		if err == io.EOF {
			break
		}
		if err != nil {
			return invalidStream
		}
		count += uint64(frame.BlockSize)
	}
	if count == 0 || (s.Info.NSamples != 0 && count != s.Info.NSamples) {
		return invalidStream
	}
	return nil
}

// 跳过 ID3v2 标签后逐帧核对 Layer III 帧长，允许末尾有 ID3v1 标签。
func checkMP3(r *bufio.Reader) error {
	var id [10]byte
	if _, err := io.ReadFull(r, id[:]); err != nil || string(id[:3]) != "ID3" || id[3] < 2 || id[3] > 4 {
		return invalidStream
	}
	size := 0
	for _, b := range id[6:] {
		if b > 127 {
			return invalidStream
		}
		size = size*128 + int(b)
	}
	if id[3] == 4 && id[5]&16 != 0 {
		size += 10
	}
	if _, err := r.Discard(size); err != nil {
		return invalidStream
	}
	for frames := 0; ; frames++ {
		var h [4]byte
		_, err := io.ReadFull(r, h[:])
		if err == io.EOF && frames > 0 {
			return nil
		}
		if err != nil {
			return invalidStream
		}
		if frames > 0 && string(h[:3]) == "TAG" {
			if _, err = r.Discard(124); err != nil {
				return invalidStream
			}
			if _, err = r.Peek(1); err == io.EOF {
				return nil
			}
			return invalidStream
		}
		version, rateIndex, bitIndex := h[1]>>3&3, h[2]>>2&3, h[2]>>4
		if h[0] != 255 || h[1]&0xe6 != 0xe2 || version == 1 || rateIndex == 3 || bitIndex == 0 || bitIndex == 15 {
			return invalidStream
		}
		sampleRate := [3]int{44100, 48000, 32000}[rateIndex]
		bitrate := [15]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}[bitIndex]
		factor := 144000
		if version != 3 {
			bitrate = [15]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}[bitIndex]
			sampleRate /= 2
			if version == 0 {
				sampleRate /= 2
			}
			factor = 72000
		}
		length := factor*bitrate/sampleRate + int(h[2]>>1&1)
		if _, err = r.Discard(length - 4); err != nil {
			return invalidStream
		}
	}
}

// Ogg 采用非反射的 CRC-32。校验页序号、校验和、编码标识和结束页。
var oggTable = func() (table [256]uint32) {
	for i := range table {
		v := uint32(i) << 24
		for range 8 {
			if v&0x80000000 != 0 {
				v = v<<1 ^ 0x04c11db7
			} else {
				v <<= 1
			}
		}
		table[i] = v
	}
	return
}()

func checkOgg(r *bufio.Reader) error {
	var page [27 + 255 + 255*255]byte
	var serial uint32
	for seq := uint32(0); ; seq++ {
		if _, err := io.ReadFull(r, page[:27]); err != nil || string(page[:4]) != "OggS" || page[4] != 0 {
			return invalidStream
		}
		end := 27 + int(page[26])
		if _, err := io.ReadFull(r, page[27:end]); err != nil {
			return invalidStream
		}
		size := end
		for _, n := range page[27:end] {
			size += int(n)
		}
		if _, err := io.ReadFull(r, page[end:size]); err != nil {
			return invalidStream
		}
		if seq == 0 {
			data := page[end:size]
			if page[5]&2 == 0 || (!bytes.HasPrefix(data, []byte("\x01vorbis")) && !bytes.HasPrefix(data, []byte("OpusHead"))) {
				return invalidStream
			}
			serial = binary.LittleEndian.Uint32(page[14:18])
		}
		if binary.LittleEndian.Uint32(page[14:18]) != serial || binary.LittleEndian.Uint32(page[18:22]) != seq {
			return invalidStream
		}
		expected := binary.LittleEndian.Uint32(page[22:26])
		clear(page[22:26])
		var sum uint32
		for _, b := range page[:size] {
			sum = sum<<8 ^ oggTable[byte(sum>>24)^b]
		}
		if sum != expected {
			return invalidStream
		}
		if page[5]&4 != 0 {
			if seq == 0 || int64(binary.LittleEndian.Uint64(page[6:14])) <= 0 {
				return invalidStream
			}
			if _, err := r.Peek(1); err != io.EOF {
				return invalidStream
			}
			return nil
		}
	}
}
