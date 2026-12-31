// icongen resizes the NekoBox launcher icon for the fpk (ICON.PNG, ICON_256.PNG,
// ui/images/icon_64.png, icon_256.png and the web panel favicon).
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

func resize(src *image.NRGBA, w, h int) *image.NRGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy0 := y * sh / h
		sy1 := (y + 1) * sh / h
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for x := 0; x < w; x++ {
			sx0 := x * sw / w
			sx1 := (x + 1) * sw / w
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			var r, g, b, a, n uint32
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					c := src.NRGBAAt(sx, sy)
					// premultiply by alpha for correct averaging
					r += uint32(c.R) * uint32(c.A)
					g += uint32(c.G) * uint32(c.A)
					b += uint32(c.B) * uint32(c.A)
					a += uint32(c.A)
					n++
				}
			}
			if n == 0 || a == 0 {
				continue
			}
			// r/g/b are already alpha-weighted sums, so divide by total alpha
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8((r + a/2) / a),
				G: uint8((g + a/2) / a),
				B: uint8((b + a/2) / a),
				A: uint8((a + n/2) / n),
			})
		}
	}
	return dst
}

func main() {
	if len(os.Args) < 3 {
		fmt.Println("usage: icongen <src.png> <outdir>")
		os.Exit(1)
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		panic(err)
	}
	b := img.Bounds()
	src := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, bb, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			src.SetNRGBA(x, y, color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(bb >> 8), uint8(a >> 8)})
		}
	}
	out := os.Args[2]
	targets := []struct {
		name string
		size int
	}{
		{"ICON.PNG", 256},
		{"ICON_256.PNG", 256},
		{"ui/images/icon_64.png", 64},
		{"ui/images/icon_256.png", 256},
		{"web-icon.png", 128},
	}
	for _, t := range targets {
		p := filepath.Join(out, t.name)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			panic(err)
		}
		of, err := os.Create(p)
		if err != nil {
			panic(err)
		}
		if err := png.Encode(of, resize(src, t.size, t.size)); err != nil {
			panic(err)
		}
		of.Close()
		fmt.Println("wrote", p)
	}
}
