package render

import (
	"math"
)

type Framebuffer struct {
	Width, Height int
	Pixels        []byte // RGBA, len = Width*Height*4
}

func NewFramebuffer(width, height int) *Framebuffer {
	return &Framebuffer{
		Width:  width,
		Height: height,
		Pixels: make([]byte, width*height*4),
	}
}

func (f *Framebuffer) SetPixel(x, y int, r, g, b uint8) {
	if x < 0 || x >= f.Width || y < 0 || y >= f.Height {
		return
	}

	i := (y*f.Width + x) * 4
	f.Pixels[i] = r
	f.Pixels[i+1] = g
	f.Pixels[i+2] = b
	f.Pixels[i+3] = 255
}

func (f *Framebuffer) Clear() {
	f.Pixels = make([]byte, f.Width*f.Height*4)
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

func (f *Framebuffer) DrawTriangle(x0, y0, x1, y1, x2, y2 int, r, g, b uint8) {
	minX := min(x0, x1, x2)
	maxX := max(x0, x1, x2)
	minY := min(y0, y1, y2)
	maxY := max(y0, y1, y2)

	// areaSign := edge(x0, y0, x1, y1, x2, y2)
	// fmt.Println(areaSign)

	// Not sure this is better!
	for x := minX; x <= maxX; x++ {
		for y := minY; y <= maxY; y++ {
			w0 := edge(x1, y1, x2, y2, x, y)
			w1 := edge(x2, y2, x0, y0, x, y)
			w2 := edge(x0, y0, x1, y1, x, y)

			if (w0 >= 0 && w1 >= 0 && w2 >= 0) || (w0 <= 0 && w1 <= 0 && w2 <= 0) {
				f.SetPixel(x, y, r, g, b)
			}
		}
	}
}

func edge(ax, ay, bx, by, px, py int) int {
    return (bx-ax)*(py-ay) - (by-ay)*(px-ax)
}
