package render

import (
	"math"
)

type Framebuffer struct {
	Width, Height int
	Pixels        []byte // RGBA, len = Width*Height*4
	DepthBuffer []float64
}

func NewFramebuffer(width, height int) *Framebuffer {
	return &Framebuffer{
		Width:  width,
		Height: height,
		Pixels: make([]byte, width*height*4),
		DepthBuffer: make([]float64, width*height),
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
	// clear(f.DepthBuffer)

	for i := range f.DepthBuffer {
    	f.DepthBuffer[i] = math.Inf(-1)
	}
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
	x0, y0 int,
	z0 float64,
	x1, y1 int,
	z1 float64,
	x2, y2 int,
	z2 float64,
	r, g, b uint8,
) {
	minX := min(x0, x1, x2)
	maxX := max(x0, x1, x2)
	minY := min(y0, y1, y2)
	maxY := max(y0, y1, y2)

	minX = max(minX, 0)
	maxX = min(maxX, f.Width-1)
	minY = max(minY, 0)
	maxY = min(maxY, f.Height-1)

	area := edge(x0, y0, x1, y1, x2, y2)
	if area >= 0 {
		return
	}

	w0 := edge(x1, y1, x2, y2, minX, minY)
	w1 := edge(x2, y2, x0, y0, minX, minY)
	w2 := edge(x0, y0, x1, y1, minX, minY)

	xStep0, xStep1, xStep2 := -(y2 - y1), -(y0 - y2), -(y1 - y0)
	yStep0, yStep1, yStep2 := x2-x1, x0-x2, x1-x0

	// Not sure this is better!
	for y := minY; y <= maxY; y++ {
		rw0, rw1, rw2 := w0, w1, w2

		for x := minX; x <= maxX; x++ {
			idx := y*f.Width + x

			if (rw0 <= 0 && rw1 <= 0 && rw2 <= 0) {
				b0 := float64(rw0) / float64(area)
				b1 := float64(rw1) / float64(area)
				b2 := float64(rw2) / float64(area)
				z := b0*z0 + b1*z1 + b2*z2

				if z > f.DepthBuffer[idx] {
					f.SetPixel(x, y, r, g, b)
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
