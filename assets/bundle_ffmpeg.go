//go:build ignore

// Compress ffmpeg.exe into assets/ffmpeg.exe.gz for embedding into QingZhen.exe.
package main

import (
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func resolveFFmpeg() (string, error) {
	if p := os.Getenv("FFMPEG_PATH"); p != "" {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		const defaultPath = `C:\ffmpeg\bin\ffmpeg.exe`
		if info, err := os.Stat(defaultPath); err == nil && info.Mode().IsRegular() {
			return defaultPath, nil
		}
	}
	return exec.LookPath("ffmpeg")
}

func resolveOutPath() string {
	if p := os.Getenv("FFMPEG_OUT"); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		return "assets/ffmpeg.exe.gz"
	}
	return "assets/ffmpeg.gz"
}

func main() {
	srcPath, err := resolveFFmpeg()
	if err != nil {
		fmt.Fprintf(os.Stderr, "locate ffmpeg: %v\n", err)
		os.Exit(1)
	}

	src, err := os.Open(srcPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open %s: %v\n", srcPath, err)
		os.Exit(1)
	}
	defer src.Close()

	outPath := resolveOutPath()
	outDir := filepath.Dir(outPath)
	tmp, err := os.CreateTemp(outDir, "ffmpeg-*.gz.tmp")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create temp: %v\n", err)
		os.Exit(1)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(tmpPath)
		}
	}()

	gz, err := gzip.NewWriterLevel(tmp, gzip.BestCompression)
	if err != nil {
		tmp.Close()
		fmt.Fprintf(os.Stderr, "gzip writer: %v\n", err)
		os.Exit(1)
	}

	n, err := io.Copy(gz, src)
	if err != nil {
		gz.Close()
		tmp.Close()
		fmt.Fprintf(os.Stderr, "compress %s: %v\n", srcPath, err)
		os.Exit(1)
	}
	if err := gz.Close(); err != nil {
		tmp.Close()
		fmt.Fprintf(os.Stderr, "finalize gzip: %v\n", err)
		os.Exit(1)
	}
	if err := tmp.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "close temp: %v\n", err)
		os.Exit(1)
	}

	if err := os.Rename(tmpPath, outPath); err != nil {
		fmt.Fprintf(os.Stderr, "rename to %s: %v\n", outPath, err)
		os.Exit(1)
	}
	cleanup = false

	info, err := os.Stat(outPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stat %s: %v\n", outPath, err)
		os.Exit(1)
	}
	fmt.Printf("Bundled %s (%d bytes) -> %s (%d bytes)\n", filepath.Clean(srcPath), n, outPath, info.Size())
}
