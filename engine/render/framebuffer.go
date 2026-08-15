package render

import (
	"math"

	"forge.meech.cloud/ameech/esker/engine/texture"
)

type Framebuffer struct {
	Width, Height int
	Pixels        []byte // RGBA, len = Width*Height*4

	// DepthBuffer holds interpolated 1/w, so larger is nearer and the cleared
	// value of zero is "infinitely far" — which is why clearing is a memset
	// rather than a fill with some sentinel.
	//
	// float32 rather than float64: this is read and written once per covered
	// pixel, so it is the most memory-traffic-sensitive array in the renderer,
	// and 24 bits of mantissa is far more depth precision than a 640x480
	// software rasterizer can use.
	DepthBuffer []float32
}

func NewFramebuffer(width, height int) *Framebuffer {
	return &Framebuffer{
		Width:       width,
		Height:      height,
		Pixels:      make([]byte, width*height*4),
		DepthBuffer: make([]float32, width*height),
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

	// clear, not a copy from a spare zeroed buffer. The old code kept a second
	// depth buffer that was allocated, never written, and memmoved over the real
	// one every frame — the same result as a memset, but reading a megabyte to
	// get it and holding a megabyte to read from.
	clear(f.DepthBuffer)
}

// Bresenham Algorithim.
//
// The segment is clipped to the framebuffer first. SetPixel does no bounds
// checking — the triangle rasterizer clamps its own bounds and doesn't want the
// branch in its inner loop — so anything drawing a line that leaves the screen
// has to be clipped here or it walks off the end of Pixels.
func (f *Framebuffer) DrawLine(x0, y0, x1, y1 int, r, g, b uint8) {
	x0, y0, x1, y1, visible := f.clipLine(x0, y0, x1, y1)
	if !visible {
		return
	}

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
	ambient float64,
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

				if float32(z) > f.DepthBuffer[idx] {
					uw := b0*sA.UVW.X + b1*sB.UVW.X + b2*sC.UVW.X
					vw := b0*sA.UVW.Y + b1*sB.UVW.Y + b2*sC.UVW.Y
					u := uw / z
					v := vw / z

					// Barycentric interpolation of the per-vertex light, which
					// is what makes shading vary across a face instead of
					// stepping at every polygon edge.
					lum := ambient + 0.85*(b0*sA.LightW+b1*sB.LightW+b2*sC.LightW)/z
					if lum > 1 {
						lum = 1
					} else if lum < 0 {
						lum = 0
					}

					r, g, b := texture.Sample(u, v)

					f.SetPixel(x, y,
						uint8(float64(r)*lum),
						uint8(float64(g)*lum),
						uint8(float64(b)*lum),
					)

					f.DepthBuffer[idx] = float32(z)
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

// Cohen–Sutherland outcodes: one bit per edge of the viewport the point is
// outside of. Two points sharing an outside bit cannot cross the screen, which
// is the cheap rejection that makes the algorithm worth using.
const (
	outLeft = 1 << iota
	outRight
	outBottom
	outTop
)

func (f *Framebuffer) outcode(x, y int) int {
	code := 0
	switch {
	case x < 0:
		code |= outLeft
	case x >= f.Width:
		code |= outRight
	}
	switch {
	case y < 0:
		code |= outTop
	case y >= f.Height:
		code |= outBottom
	}
	return code
}

// clipLine trims a segment to the framebuffer, reporting whether anything of it
// survives.
func (f *Framebuffer) clipLine(x0, y0, x1, y1 int) (int, int, int, int, bool) {
	code0 := f.outcode(x0, y0)
	code1 := f.outcode(x1, y1)

	for {
		switch {
		case code0|code1 == 0:
			return x0, y0, x1, y1, true // both ends inside
		case code0&code1 != 0:
			return 0, 0, 0, 0, false // both outside the same edge
		}

		// Clip whichever end is still outside, then re-test.
		outside := code0
		if outside == 0 {
			outside = code1
		}

		var x, y int
		switch {
		case outside&outTop != 0:
			x = x0 + (x1-x0)*(0-y0)/(y1-y0)
			y = 0
		case outside&outBottom != 0:
			yMax := f.Height - 1
			x = x0 + (x1-x0)*(yMax-y0)/(y1-y0)
			y = yMax
		case outside&outLeft != 0:
			y = y0 + (y1-y0)*(0-x0)/(x1-x0)
			x = 0
		default: // outRight
			xMax := f.Width - 1
			y = y0 + (y1-y0)*(xMax-x0)/(x1-x0)
			x = xMax
		}

		if outside == code0 {
			x0, y0 = x, y
			code0 = f.outcode(x0, y0)
		} else {
			x1, y1 = x, y
			code1 = f.outcode(x1, y1)
		}
	}
}
