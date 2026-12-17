package main

import (
	"encoding/binary"
	"errors"
	"io"
	"os"

	"git.taurusxin.com/taurusxin/ncmdump-go/ncmcrypt"
)

var errNCM = errors.New("NCM 文件结构不完整")

// 在调用上游库前核对容器长度，拒绝越界和异常分配。
func payloadSize(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	var header [14]byte
	if _, err = io.ReadFull(f, header[:]); err != nil || string(header[:8]) != "CTENFDAM" {
		return 0, errNCM
	}
	key := int64(binary.LittleEndian.Uint32(header[10:]))
	if key < 32 || key%16 != 0 || key > 64<<10 {
		return 0, errNCM
	}
	var field [4]byte
	if _, err = f.ReadAt(field[:], 14+key); err != nil {
		return 0, errNCM
	}
	meta := int64(binary.LittleEndian.Uint32(field[:]))
	if meta > 16<<20 || (meta > 0 && meta < 22) {
		return 0, errNCM
	}
	pos := 23 + key + meta
	var fields [8]byte
	if _, err = f.ReadAt(fields[:], pos); err != nil {
		return 0, errNCM
	}
	frame := int64(binary.LittleEndian.Uint32(fields[:4]))
	image := int64(binary.LittleEndian.Uint32(fields[4:]))
	size := info.Size() - pos - 8 - frame
	if image > frame || image > 64<<20 || size <= 0 {
		return 0, errNCM
	}
	return size, nil
}

// 第三方库会持有输入句柄，并可能因损坏的头部引发异常，单文件在独立进程内运行。
func extractNCM(path string) error {
	size, err := payloadSize(path)
	if err != nil {
		return err
	}
	if err = os.Mkdir("result", 0700); err != nil {
		return err
	}
	song, err := ncmcrypt.NewNeteaseCloudMusic(path)
	if err != nil {
		return err
	}
	ok, err := song.Dump("result")
	if err != nil {
		return err
	}
	if !ok {
		return errNCM
	}
	info, err := os.Stat(song.GetDumpFilePath())
	if err != nil || info.Size() != size {
		return errNCM
	}
	return nil
}
