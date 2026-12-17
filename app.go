package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx    context.Context
	active atomic.Bool
}

type Item struct {
	Path string
	Name string
	Kind string
}
type Scan struct {
	Files   []Item
	Skipped int
	Issues  []string
}

func (a *App) PickFiles() ([]string, error) {
	return runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "添加音乐文件", Filters: []runtime.FileFilter{{DisplayName: "网易云音乐与 QQ 音乐", Pattern: "*.ncm;*.mflac;*.mgg"}},
	})
}

func (a *App) PickFolder(output bool) (string, error) {
	title := "添加音乐文件夹"
	if output {
		title = "选择保存位置"
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: title, CanCreateDirectories: output})
}

func kind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ncm":
		return "ncm"
	case ".mflac":
		return "mflac"
	case ".mgg":
		return "mgg"
	}
	return ""
}

func (a *App) Import(paths []string) Scan {
	scan := Scan{Files: []Item{}, Issues: []string{}}
	seen := map[string]bool{}
	for _, root := range paths {
		if !filepath.IsAbs(root) {
			scan.Issues = append(scan.Issues, "路径无效")
			continue
		}
		err := filepath.WalkDir(filepath.Clean(root), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				scan.Issues = append(scan.Issues, filepath.Base(path)+" 无法读取")
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".yinyu-") {
					return filepath.SkipDir
				}
				return nil
			}
			k := kind(path)
			key := strings.ToLower(path)
			if !d.Type().IsRegular() || k == "" || seen[key] {
				scan.Skipped++
				return nil
			}
			seen[key] = true
			scan.Files = append(scan.Files, Item{path, d.Name(), k})
			return nil
		})
		if err != nil {
			scan.Issues = append(scan.Issues, err.Error())
		}
	}
	return scan
}

func (a *App) Convert(path, output string) (string, error) {
	if !a.active.CompareAndSwap(false, true) {
		return "", errors.New("请等待当前文件处理完成")
	}
	defer a.active.Store(false)
	if !filepath.IsAbs(path) || kind(path) == "" {
		return "", errors.New("不支持此文件类型")
	}
	if output == "" {
		output = filepath.Dir(path)
	}
	if !filepath.IsAbs(output) {
		return "", errors.New("保存位置无效")
	}
	return convert(path, output)
}

func (a *App) OpenFolder(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("路径无效")
	}
	st, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("找不到文件或文件夹：%w", err)
	}
	if !st.IsDir() {
		path = filepath.Dir(path)
	}
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), filepath.Clean(path))
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
