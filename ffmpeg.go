package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var (
	embeddedMu   sync.Mutex
	embeddedPath string
	extractMu    sync.Mutex
)

func ensureEmbeddedFFmpeg() (string, error) {
	embeddedMu.Lock()
	defer embeddedMu.Unlock()

	if embeddedPath != "" {
		if info, err := os.Stat(embeddedPath); err == nil && info.Mode().IsRegular() {
			return embeddedPath, nil
		}
		embeddedPath = ""
	}

	path, err := extractEmbeddedFFmpeg()
	if err != nil {
		return "", err
	}
	embeddedPath = path
	return path, nil
}

func portableDataDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return portableDataDirFor(exe)
}

func portableDataDirFor(exePath string) string {
	exeDir := filepath.Dir(exePath)
	candidates := []string{filepath.Join(exeDir, "data")}
	if filepath.Base(exeDir) == "MacOS" && filepath.Base(filepath.Dir(exeDir)) == "Contents" {
		candidates = append(candidates, filepath.Clean(filepath.Join(exeDir, "..", "..", "..", "data")))
	}
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

func extractEmbeddedFFmpeg() (string, error) {
	if len(embeddedFFmpeg) == 0 {
		if path, err := exec.LookPath("ffmpeg"); err == nil {
			return path, nil
		}
		return "", errors.New("未找到内置或系统 FFmpeg")
	}
	if dir := portableDataDir(); dir != "" {
		if path, err := extractFFmpegInDir(dir, embeddedFFmpeg); err == nil {
			return path, nil
		}
	}

	cacheDir, err := os.UserCacheDir()
	if err == nil && cacheDir != "" {
		if path, extractErr := extractFFmpeg(cacheDir, embeddedFFmpeg); extractErr == nil {
			return path, nil
		} else {
			err = extractErr
		}
	}

	tempDir := os.TempDir()
	if tempDir != "" && tempDir != cacheDir {
		return extractFFmpeg(tempDir, embeddedFFmpeg)
	}
	if err != nil {
		return "", err
	}
	return "", errors.New("无法确定缓存目录")
}

func extractFFmpeg(cacheRoot string, payload []byte) (string, error) {
	return extractFFmpegInDir(filepath.Join(cacheRoot, "QingZhen"), payload)
}

func extractFFmpegInDir(baseDir string, payload []byte) (string, error) {
	extractMu.Lock()
	defer extractMu.Unlock()

	if len(payload) < 18 {
		return "", errors.New("内置 FFmpeg 数据无效")
	}
	wantSize := int64(binary.LittleEndian.Uint32(payload[len(payload)-4:]))
	if wantSize <= 0 {
		return "", errors.New("内置 FFmpeg 大小无效")
	}

	sum := sha256.Sum256(payload)
	tag := "ffmpeg-" + hex.EncodeToString(sum[:8])
	dir := filepath.Join(baseDir, tag)
	target := filepath.Join(dir, ffmpegBinaryName)

	if info, err := os.Stat(target); err == nil && info.Mode().IsRegular() && info.Size() == wantSize {
		if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
			_ = os.Chmod(target, 0755)
		}
		return target, nil
	}

	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}

	gz, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return "", err
	}

	tmpFile, err := os.CreateTemp(dir, "ffmpeg-*.tmp")
	if err != nil {
		gz.Close()
		return "", err
	}
	tmp := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(tmp)
		}
	}()

	n, err := io.Copy(tmpFile, gz)
	if err != nil {
		gz.Close()
		tmpFile.Close()
		return "", err
	}
	if err := gz.Close(); err != nil {
		tmpFile.Close()
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		return "", err
	}
	if n != wantSize {
		return "", fmt.Errorf("内置 FFmpeg 解压大小不匹配：got %d, want %d", n, wantSize)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmp, 0755); err != nil {
			return "", err
		}
	}

	if err := os.Rename(tmp, target); err != nil {
		if info, statErr := os.Stat(target); statErr == nil && info.Mode().IsRegular() && info.Size() == wantSize {
			return target, nil
		}
		return "", err
	}
	cleanup = false

	cleanupStaleFFmpeg(baseDir, tag)
	return target, nil
}

func cleanupStaleFFmpeg(baseDir, keepTag string) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == keepTag || !strings.HasPrefix(name, "ffmpeg-") {
			continue
		}
		_ = os.RemoveAll(filepath.Join(baseDir, name))
	}
}
