//go:build ignore

// Build and package QingZhen as a green portable Windows x64 folder and ZIP archive.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	portableName = "QingZhen-portable-windows-amd64"
	distDir      = "dist"
)

func must(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "package portable: %v\n", err)
		os.Exit(1)
	}
}

func writeCRLF(path, text string) error {
	normalized := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	return os.WriteFile(path, []byte(normalized), 0644)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func buildZip(srcDir, rootName, zipPath string) (int64, string, error) {
	tmpFile, err := os.CreateTemp(filepath.Dir(zipPath), portableName+"-*.zip.tmp")
	if err != nil {
		return 0, "", err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(tmpPath)
		}
	}()

	zw := zip.NewWriter(tmpFile)
	err = filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == srcDir {
			return nil
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		entryName := filepath.ToSlash(filepath.Join(rootName, rel))
		if d.IsDir() {
			_, err := zw.Create(entryName + "/")
			return err
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = entryName
		hdr.Method = zip.Deflate

		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(w, f)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if err != nil {
		zw.Close()
		tmpFile.Close()
		return 0, "", err
	}
	if err := zw.Close(); err != nil {
		tmpFile.Close()
		return 0, "", err
	}
	if err := tmpFile.Close(); err != nil {
		return 0, "", err
	}
	if err := os.Rename(tmpPath, zipPath); err != nil {
		return 0, "", err
	}
	cleanup = false

	f, err := os.Open(zipPath)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

func main() {
	if info, err := os.Stat("assets/ffmpeg.exe.gz"); err != nil || !info.Mode().IsRegular() {
		must(fmt.Errorf("assets/ffmpeg.exe.gz 不存在，请先运行 go run assets/bundle_ffmpeg.go"))
	}

	pkgDir := filepath.Join(distDir, portableName)
	dataDir := filepath.Join(pkgDir, "data")
	exePath := filepath.Join(pkgDir, "QingZhen.exe")
	zipPath := filepath.Join(distDir, portableName+".zip")
	shaPath := zipPath + ".sha256"

	must(os.RemoveAll(pkgDir))
	must(os.MkdirAll(dataDir, 0755))

	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-H windowsgui -s -w", "-o", exePath, ".")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	must(cmd.Run())

	exeInfo, err := os.Stat(exePath)
	must(err)

	must(writeCRLF(filepath.Join(dataDir, ".portable"), "# 便携模式数据目录：主题偏好与内置 FFmpeg 缓存将保存在此目录中。\n"))

	readme := `轻帧 · 视频压缩（绿色便携版）
==============================

一、绿色便携说明
- 适用系统：Windows 10 / 11 x64，解压即用，无需安装 FFmpeg 或额外运行库。
- 便携数据目录：同目录下的 data 文件夹用于保存界面主题偏好和内置 FFmpeg 解压缓存，不会写入系统用户目录（%APPDATA% / %LOCALAPPDATA%）或注册表。
- 如需卸载，直接删除整个文件夹即可，不留残留。

二、主要功能
- 拖拽视频或点击“添加视频”批量加入队列，支持 MP4、MKV、MOV、AVI 等常见格式。
- 三档快捷预设（高清 / 均衡 / 小体积）与 CRF 微调（16–45），平衡画质与体积。
- 支持 H.264、H.265 (HEVC)、AV1 编码器；启动时自动检测 NVIDIA NVENC 硬件加速，硬件编码失败时自动回退 CPU，保证稳定完成。
- 支持输出分辨率限制、帧率上限（最高 60 / 30 / 24 fps，不升帧）、音轨选择（全部音轨 / 仅主音轨）与 AAC 音频码率调节（64–256 kbps）。
- 右侧设置项旁均带有“?”悬停使用提示，方便随时查看参数说明。

三、开源许可说明
- 本程序内置 FFmpeg 9.1 静态版可执行文件，FFmpeg 相关组件遵循 GPLv3 开源协议（详见同目录 FFMPEG-LICENSE.txt，如有提供）。
`
	must(writeCRLF(filepath.Join(pkgDir, "使用说明.txt"), readme))

	const licenseSrc = `C:\ffmpeg\LICENSE`
	if info, err := os.Stat(licenseSrc); err == nil && info.Mode().IsRegular() {
		must(copyFile(licenseSrc, filepath.Join(pkgDir, "FFMPEG-LICENSE.txt")))
	}

	zipSize, sumHex, err := buildZip(pkgDir, portableName, zipPath)
	must(err)

	must(writeCRLF(shaPath, fmt.Sprintf("%s *%s.zip\n", sumHex, portableName)))

	fmt.Printf("Portable folder: %s\n", pkgDir)
	fmt.Printf("QingZhen.exe:    %d bytes\n", exeInfo.Size())
	fmt.Printf("Portable ZIP:    %s (%d bytes)\n", zipPath, zipSize)
	fmt.Printf("SHA-256:         %s\n", sumHex)
}
