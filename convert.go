package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// 每项任务使用保存目录内的新工作区，保证最终移动在同一个文件系统内完成。
func convert(src, out string) (string, error) {
	info, err := os.Lstat(src)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "", errors.New("源文件不存在、为空或无法读取")
	}
	dir, err := os.MkdirTemp(out, ".yinyu-")
	if err != nil {
		return "", fmt.Errorf("无法在保存位置创建工作目录：%w", err)
	}
	defer os.RemoveAll(dir)
	app, err := os.Executable()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var result string
	if kind(src) == "ncm" {
		result, err = runNCM(ctx, app, src, dir)
	} else {
		result, err = runQQ(ctx, filepath.Join(filepath.Dir(app), "tools", "qqmusic_des.exe"), src, dir)
	}
	if err != nil {
		return "", err
	}
	if err := worker(ctx, dir, app, "--check-audio", result).Run(); err != nil {
		if ctx.Err() != nil {
			return "", errors.New("音频校验超时，未保存")
		}
		return "", invalidStream
	}
	stem := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	if stem == "" {
		return "", errors.New("文件缺少名称")
	}
	dst := filepath.Join(out, stem+filepath.Ext(result))
	if err := publish(result, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// MoveFile 不允许替换目标，避免检查和写入之间被其他程序占用。
func publish(src, dst string) error {
	from, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	if err = windows.MoveFile(from, to); err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) {
			return fmt.Errorf("已有 %s，未覆盖，请更换保存位置", filepath.Base(dst))
		}
		return fmt.Errorf("保存失败：%w", err)
	}
	return nil
}

func worker(ctx context.Context, dir, exe string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}

func runNCM(ctx context.Context, app, src, dir string) (string, error) {
	cmd := worker(ctx, dir, app, "--ncm-worker", src)
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", errors.New("网易云任务超时")
		}
		if _, ok := err.(*exec.ExitError); !ok {
			return "", fmt.Errorf("无法运行网易云转换程序：%w", err)
		}
		return "", errors.New("NCM 解析失败，请检查文件是否完整或保存空间是否充足")
	}
	files, err := os.ReadDir(filepath.Join(dir, "result"))
	if err != nil || len(files) != 1 || !files[0].Type().IsRegular() {
		return "", errors.New("未得到有效的 NCM 转换结果")
	}
	return filepath.Join(dir, "result", files[0].Name()), nil
}

func copyInput(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

func runQQ(ctx context.Context, exe, src, dir string) (string, error) {
	if _, err := os.Stat(exe); err != nil {
		return "", errors.New("缺少 tools 目录中的 QQ 转换工具，请检查解压是否完整")
	}
	// 上游按目录处理。每次只放一首，保留原始文件名并规范扩展名。
	folder := filepath.Join(dir, "input")
	if err := os.Mkdir(folder, 0700); err != nil {
		return "", err
	}
	stem := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	input := filepath.Join(folder, stem+"."+kind(src))
	if err := copyInput(src, input); err != nil {
		return "", fmt.Errorf("准备 QQ 文件失败：%w", err)
	}
	cmd := worker(ctx, dir, exe)
	cmd.Stdin = strings.NewReader("n\n" + folder + "\n")
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", errors.New("QQ 音乐任务超时")
		}
		if _, ok := err.(*exec.ExitError); !ok {
			return "", fmt.Errorf("无法启动 QQ 转换工具：%w", err)
		}
		return "", errors.New("QQ 转换失败，请保持 QQ 音乐运行，并检查版本和文件是否受支持")
	}
	ext := map[string]string{"mflac": ".flac", "mgg": ".ogg"}[kind(src)]
	output := filepath.Join(dir, "output")
	files, err := os.ReadDir(output)
	if err != nil || len(files) != 1 || !files[0].Type().IsRegular() || files[0].Name() != stem+ext {
		return "", errors.New("QQ 工具未生成预期文件，请检查客户端版本和文件")
	}
	return filepath.Join(output, stem+ext), nil
}
