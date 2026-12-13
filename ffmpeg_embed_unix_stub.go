//go:build !windows && !embed_ffmpeg

package main

var embeddedFFmpeg []byte

const ffmpegBinaryName = "ffmpeg"
