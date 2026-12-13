//go:build ignore

// Build and package QingZhen as a green portable archive for Windows, macOS, or Linux.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const distDir = "dist"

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

func writeLF(path, text string) error {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	return os.WriteFile(path, []byte(normalized), 0644)
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func fileSHA256(path string) (int64, string, error) {
	f, err := os.Open(path)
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

func buildZip(srcDir, rootName, zipPath string) (int64, string, error) {
	tmpFile, err := os.CreateTemp(filepath.Dir(zipPath), rootName+"-*.zip.tmp")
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
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			hdr := &zip.FileHeader{Name: entryName + "/"}
			hdr.SetMode(info.Mode())
			_, err := zw.CreateHeader(hdr)
			return err
		}

		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = entryName
		hdr.Method = zip.Deflate
		hdr.SetMode(info.Mode())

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
	return fileSHA256(zipPath)
}

func buildTarGz(srcDir, rootName, tgzPath string) (int64, string, error) {
	tmpFile, err := os.CreateTemp(filepath.Dir(tgzPath), rootName+"-*.tar.gz.tmp")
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

	gw, err := gzip.NewWriterLevel(tmpFile, gzip.BestCompression)
	if err != nil {
		tmpFile.Close()
		return 0, "", err
	}
	tw := tar.NewWriter(gw)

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
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = entryName
		if d.IsDir() {
			hdr.Name += "/"
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(tw, f)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if err != nil {
		tw.Close()
		gw.Close()
		tmpFile.Close()
		return 0, "", err
	}
	if err := tw.Close(); err != nil {
		gw.Close()
		tmpFile.Close()
		return 0, "", err
	}
	if err := gw.Close(); err != nil {
		tmpFile.Close()
		return 0, "", err
	}
	if err := tmpFile.Close(); err != nil {
		return 0, "", err
	}
	if err := os.Rename(tmpPath, tgzPath); err != nil {
		return 0, "", err
	}
	cleanup = false
	return fileSHA256(tgzPath)
}

func osLabel() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}
	return runtime.GOOS
}

func main() {
	version := flag.String("version", "", "optional release version tag (e.g. v1.0.0)")
	flag.Parse()

	pkgName := fmt.Sprintf("QingZhen-portable-%s-%s", osLabel(), runtime.GOARCH)
	if *version != "" {
		pkgName = fmt.Sprintf("QingZhen-%s-%s-%s", *version, osLabel(), runtime.GOARCH)
	}

	pkgDir := filepath.Join(distDir, pkgName)
	dataDir := filepath.Join(pkgDir, "data")
	must(os.RemoveAll(pkgDir))
	must(os.MkdirAll(dataDir, 0755))

	var exePath string
	var buildArgs []string
	switch runtime.GOOS {
	case "windows":
		if info, err := os.Stat("assets/ffmpeg.exe.gz"); err != nil || !info.Mode().IsRegular() {
			must(fmt.Errorf("assets/ffmpeg.exe.gz 不存在，请先运行 go run assets/bundle_ffmpeg.go"))
		}
		exePath = filepath.Join(pkgDir, "QingZhen.exe")
		buildArgs = []string{"build", "-trimpath", "-ldflags=-H windowsgui -s -w", "-o", exePath, "."}
	case "darwin":
		if info, err := os.Stat("assets/ffmpeg.gz"); err != nil || !info.Mode().IsRegular() {
			must(fmt.Errorf("assets/ffmpeg.gz 不存在，请先运行 go run assets/bundle_ffmpeg.go"))
		}
		appDir := filepath.Join(pkgDir, "QingZhen.app")
		contentsDir := filepath.Join(appDir, "Contents")
		macOSDir := filepath.Join(contentsDir, "MacOS")
		resDir := filepath.Join(contentsDir, "Resources")
		must(os.MkdirAll(macOSDir, 0755))
		must(os.MkdirAll(resDir, 0755))
		exePath = filepath.Join(macOSDir, "QingZhen")
		buildArgs = []string{"build", "-tags", "embed_ffmpeg", "-trimpath", "-ldflags=-s -w", "-o", exePath, "."}
		plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>zh_CN</string>
	<key>CFBundleExecutable</key>
	<string>QingZhen</string>
	<key>CFBundleIdentifier</key>
	<string>dev.harenk1337.qingzhen</string>
	<key>CFBundleName</key>
	<string>轻帧 QingZhen</string>
	<key>CFBundleDisplayName</key>
	<string>轻帧 QingZhen</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>` + strings.TrimPrefix(*version, "v") + `</string>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
`
		must(writeLF(filepath.Join(contentsDir, "Info.plist"), plist))
		if _, err := os.Stat("assets/icon.png"); err == nil {
			must(copyFile("assets/icon.png", filepath.Join(resDir, "icon.png"), 0644))
		}
	default:
		if info, err := os.Stat("assets/ffmpeg.gz"); err != nil || !info.Mode().IsRegular() {
			must(fmt.Errorf("assets/ffmpeg.gz 不存在，请先运行 go run assets/bundle_ffmpeg.go"))
		}
		exePath = filepath.Join(pkgDir, "qingzhen")
		buildArgs = []string{"build", "-tags", "embed_ffmpeg", "-trimpath", "-ldflags=-s -w", "-o", exePath, "."}
	}

	cmd := exec.Command("go", buildArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	must(cmd.Run())
	if runtime.GOOS != "windows" {
		must(os.Chmod(exePath, 0755))
	}

	exeInfo, err := os.Stat(exePath)
	must(err)

	writeDoc := writeLF
	if runtime.GOOS == "windows" {
		writeDoc = writeCRLF
	}
	must(writeDoc(filepath.Join(dataDir, ".portable"), "# 便携模式数据目录：主题偏好与内置 FFmpeg 缓存将保存在此目录中。\n"))

	platformTip := "- 适用系统：Windows 10 / 11 x64，解压即用，无需安装 FFmpeg 或额外运行库。\n"
	switch runtime.GOOS {
	case "darwin":
		platformTip = "- 适用系统：macOS (Apple Silicon)，解压后将 QingZhen.app 与 data 目录放在一起即可便携使用。\n- 首次打开如遇“无法验证开发者”提示，请在终端执行：xattr -dr com.apple.quarantine QingZhen.app\n"
	case "linux":
		platformTip = "- 适用系统：Linux x64（桌面环境需安装 GTK3 / WebKitGTK 系统图形库），解压后运行 ./qingzhen 即可。\n"
	}

	readme := `轻帧 · 视频压缩（绿色便携版）
==============================

一、绿色便携说明
` + platformTip + `- 便携数据目录：同目录下的 data 文件夹用于保存界面主题偏好和内置 FFmpeg 解压缓存，不会写入系统用户配置目录。
- 如需卸载，直接删除整个文件夹即可，不留残留。

二、主要功能
- 拖拽视频或点击“添加视频”批量加入队列，支持 MP4、MKV、MOV、AVI 等常见格式。
- 三档快捷预设（高清 / 均衡 / 小体积）与 CRF 微调（16–45），平衡画质与体积。
- 支持 H.264、H.265 (HEVC)、AV1（SVT-AV1 + dav1d）编码器；Windows / Linux 支持检测 NVIDIA NVENC 硬件加速并自动回退 CPU。
- 支持输出分辨率限制、帧率上限（最高 60 / 30 / 24 fps，不升帧）、音轨选择（全部音轨 / 仅主音轨）与 AAC 音频码率调节（64–256 kbps）。
- 右侧设置项旁均带有“?”悬停使用提示，方便随时查看参数说明。

三、开源许可说明
- 本程序基于 GNU GPLv3 开源，内置裁剪编译的 FFmpeg 9.1 静态版遵循 GPLv3 开源协议（详见同目录 FFMPEG-LICENSE.txt）。
`
	must(writeDoc(filepath.Join(pkgDir, "使用说明.txt"), readme))

	if info, err := os.Stat("LICENSE"); err == nil && info.Mode().IsRegular() {
		must(copyFile("LICENSE", filepath.Join(pkgDir, "FFMPEG-LICENSE.txt"), 0644))
	} else if runtime.GOOS == "windows" {
		const licenseSrc = `C:\ffmpeg\LICENSE`
		if info, err := os.Stat(licenseSrc); err == nil && info.Mode().IsRegular() {
			must(copyFile(licenseSrc, filepath.Join(pkgDir, "FFMPEG-LICENSE.txt"), 0644))
		}
	}

	var archivePath string
	var archiveSize int64
	var sumHex string
	if runtime.GOOS == "linux" {
		archivePath = filepath.Join(distDir, pkgName+".tar.gz")
		archiveSize, sumHex, err = buildTarGz(pkgDir, pkgName, archivePath)
	} else {
		archivePath = filepath.Join(distDir, pkgName+".zip")
		archiveSize, sumHex, err = buildZip(pkgDir, pkgName, archivePath)
	}
	must(err)

	shaPath := archivePath + ".sha256"
	must(writeDoc(shaPath, fmt.Sprintf("%s *%s\n", sumHex, filepath.Base(archivePath))))

	fmt.Printf("Portable folder: %s\n", pkgDir)
	fmt.Printf("Executable:      %s (%d bytes)\n", exePath, exeInfo.Size())
	fmt.Printf("Archive:         %s (%d bytes)\n", archivePath, archiveSize)
	fmt.Printf("SHA-256:         %s\n", sumHex)
}
