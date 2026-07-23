package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"

	"github.com/fogleman/gg"
)

func main() {
	const sz = 256
	dc := gg.NewContext(sz, sz)

	// Transparent background
	dc.SetRGBA(0, 0, 0, 0)
	dc.Clear()

	// Indigo rounded square
	dc.SetRGB(0.239, 0.322, 0.969)
	dc.DrawRoundedRectangle(6, 6, sz-12, sz-12, 52)
	dc.Fill()

	// White arrows
	dc.SetRGB(1, 1, 1)
	drawArrow(dc, sz, false, sz*0.17, sz*0.34) // top: →
	drawArrow(dc, sz, true, sz*0.17, sz*0.66)  // bottom: ←

	writeIco("convert.ico", dc)
}

func drawArrow(dc *gg.Context, sz int, flip bool, xMargin, yCenter float64) {
	w := float64(sz) - xMargin*2
	shaftH := float64(sz) * 0.08
	headW := float64(sz) * 0.15
	headH := float64(sz) * 0.22
	shaftW := w - headW
	shaftY := yCenter - shaftH/2

	if !flip {
		dc.DrawRectangle(xMargin, shaftY, shaftW, shaftH)
		dc.Fill()
		tx := xMargin + shaftW
		dc.MoveTo(tx, yCenter-headH/2)
		dc.LineTo(tx+headW, yCenter)
		dc.LineTo(tx, yCenter+headH/2)
		dc.ClosePath()
		dc.Fill()
	} else {
		dc.DrawRectangle(xMargin+headW, shaftY, shaftW, shaftH)
		dc.Fill()
		dc.MoveTo(xMargin+headW, yCenter-headH/2)
		dc.LineTo(xMargin, yCenter)
		dc.LineTo(xMargin+headW, yCenter+headH/2)
		dc.ClosePath()
		dc.Fill()
	}
}

func writeIco(path string, dc *gg.Context) {
	img := dc.Image()
	var pngBuf bytes.Buffer
	png.Encode(&pngBuf, img)
	data := pngBuf.Bytes()

	f, _ := os.Create(path)
	defer f.Close()

	binary.Write(f, binary.LittleEndian, uint16(0))
	binary.Write(f, binary.LittleEndian, uint16(1))
	binary.Write(f, binary.LittleEndian, uint16(1))
	f.Write([]byte{0, 0, 0, 0})
	binary.Write(f, binary.LittleEndian, uint16(1))
	binary.Write(f, binary.LittleEndian, uint16(32))
	binary.Write(f, binary.LittleEndian, uint32(len(data)))
	binary.Write(f, binary.LittleEndian, uint32(22))
	f.Write(data)
}
