package render

import (
	"math"

	"forge.meech.cloud/ameech/esker/engine/texture"
)

type Framebuffer struct {
	Width, Height    int
	Pixels           []byte // RGBA, len = Width*Height*4
	DepthBuffer      []float64
	emptyDepthBuffer []float64
}

func NewFramebuffer(width, height int) *Framebuffer {
	return &Framebuffer{
		Width:            width,
		Height:           height,
		Pixels:           make([]byte, width*height*4),
		DepthBuffer:      make([]float64, width*height),
		emptyDepthBuffer: make([]float64, width*height),
	}
}

func (f *Framebuffer) SetPixel(x, y int, r, g, b uint8) {
	i := (y*f.Width + x) * 4
	f.Pixels[i] = r
	f.Pixels[i+1] = g
	f.Pixels[i+2] = b
	f.Pixels[i+3] = 255
}

func (f *Framebuffer) Clear() {
	clear(f.Pixels)
	copy(f.DepthBuffer, f.emptyDepthBuffer)
}

// Bresenham Algorithim
func (f *Framebuffer) DrawLine(x0, y0, x1, y1 int, r, g, b uint8) {
	dx := math.Abs(float64(x1 - x0))
	sx := -1
	if x0 < x1 {
		sx = 1
	}

	dy := -math.Abs(float64(y1 - y0))
	sy := -1
	if y0 < y1 {
		sy = 1
	}

	error := dx + dy

	for {
		f.SetPixel(x0, y0, r, g, b)
		e2 := 2 * error
		if e2 >= dy {
			if x0 == x1 {
				break
			}

			error = error + dy
			x0 = x0 + sx
		}

		if e2 <= dx {
			if y0 == y1 {
				break
			}

			error = error + dx
			y0 = y0 + sy
		}
	}
}

// Uses Barycentric Coordinates
func (f *Framebuffer) DrawWireTriangle(x0, y0, x1, y1, x2, y2 int, r, g, b uint8) {
	f.DrawLine(x0, y0, x1, y1, r, g, b)
	f.DrawLine(x1, y1, x2, y2, r, g, b)
	f.DrawLine(x2, y2, x0, y0, r, g, b)
}

func (f *Framebuffer) DrawTriangle(
	sA, sB, sC ScreenVertex,
	texture *texture.Texture,
	light float64,
) {
	minX := min(sA.X, sB.X, sC.X)
	maxX := max(sA.X, sB.X, sC.X)
	minY := min(sA.Y, sB.Y, sC.Y)
	maxY := max(sA.Y, sB.Y, sC.Y)

	minX = max(minX, 0)
	maxX = min(maxX, f.Width-1)
	minY = max(minY, 0)
	maxY = min(maxY, f.Height-1)

	area := edge(sA.X, sA.Y, sB.X, sB.Y, sC.X, sC.Y)
	if area >= 0 {
		return
	}
	invArea := 1 / float64(area)

	w0 := edge(sB.X, sB.Y, sC.X, sC.Y, minX, minY)
	w1 := edge(sC.X, sC.Y, sA.X, sA.Y, minX, minY)
	w2 := edge(sA.X, sA.Y, sB.X, sB.Y, minX, minY)

	xStep0, xStep1, xStep2 := -(sC.Y - sB.Y), -(sA.Y - sC.Y), -(sB.Y - sA.Y)
	yStep0, yStep1, yStep2 := sC.X-sB.X, sA.X-sC.X, sB.X-sA.X

	lum := ambient + 0.85*light
	if lum > 1 {
		lum = 1
	}

	// Not sure this is better!
	for y := minY; y <= maxY; y++ {
		rw0, rw1, rw2 := w0, w1, w2

		for x := minX; x <= maxX; x++ {
			idx := y*f.Width + x

			if rw0 <= 0 && rw1 <= 0 && rw2 <= 0 {
				b0 := float64(rw0) * invArea
				b1 := float64(rw1) * invArea
				b2 := float64(rw2) * invArea
				z := b0*sA.InvW + b1*sB.InvW + b2*sC.InvW

				if z > f.DepthBuffer[idx] {
					uw := b0*sA.UVW.X + b1*sB.UVW.X + b2*sC.UVW.X
					vw := b0*sA.UVW.Y + b1*sB.UVW.Y + b2*sC.UVW.Y
					u := uw / z
					v := vw / z

					r, g, b := texture.Sample(u, v)

					f.SetPixel(x, y,
						uint8(float64(r)*lum),
						uint8(float64(g)*lum),
						uint8(float64(b)*lum),
					)

					f.DepthBuffer[idx] = z
				}
			}

			rw0 += xStep0
			rw1 += xStep1
			rw2 += xStep2
		}

		w0 += yStep0
		w1 += yStep1
		w2 += yStep2
	}
}

func edge(ax, ay, bx, by, px, py int) int {
	return (bx-ax)*(py-ay) - (by-ay)*(px-ax)
}
