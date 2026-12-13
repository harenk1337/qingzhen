//go:build ignore

// Generate the PNG for MyGo and a multi-resolution ICO for Windows.
package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"

	"github.com/egoist/mygo/ui"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	data, err := os.ReadFile("assets/icon.svg")
	must(err)
	icon := ui.MustParseSVG(data)
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	var header, images bytes.Buffer
	write := func(v any) { must(binary.Write(&header, binary.LittleEndian, v)) }
	write([3]uint16{0, 1, uint16(len(sizes))})
	for _, n := range sizes {
		var img bytes.Buffer
		must(png.Encode(&img, icon.Image(n, n, nil)))
		if n == 256 {
			must(os.WriteFile("assets/icon.png", img.Bytes(), 0644))
		}
		write([4]byte{byte(n), byte(n), 0, 0})
		write([2]uint16{1, 32})
		write([2]uint32{uint32(img.Len()), uint32(6 + 16*len(sizes) + images.Len())})
		images.Write(img.Bytes())
	}
	must(os.WriteFile("assets/icon.ico", append(header.Bytes(), images.Bytes()...), 0644))
}
