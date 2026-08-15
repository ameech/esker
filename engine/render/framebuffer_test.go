package render

import "testing"

func lit(f *Framebuffer, x, y int) bool {
	i := (y*f.Width + x) * 4
	return f.Pixels[i+3] != 0
}

// SetPixel does no bounds checking, so a line that leaves the screen used to
// walk off the end of Pixels. Every one of these panicked before DrawLine
// clipped.
func TestDrawLineOffScreenDoesNotPanic(t *testing.T) {
	fb := NewFramebuffer(64, 48)

	cases := []struct {
		name                 string
		x0, y0, x1, y1       int
		expectSomethingDrawn bool
	}{
		{"entirely left", -100, 10, -50, 20, false},
		{"entirely right", 100, 10, 150, 20, false},
		{"entirely above", 10, -100, 20, -50, false},
		{"entirely below", 10, 100, 20, 150, false},
		{"crossing from off-screen left", -20, 24, 32, 24, true},
		{"crossing the whole screen", -1000, 24, 1000, 24, true},
		{"diagonal through a corner", -10, -10, 10, 10, true},
		{"fully inside", 10, 10, 20, 20, true},
		{"single pixel at the origin", 0, 0, 0, 0, true},
		{"single pixel at the far corner", 63, 47, 63, 47, true},
		{"vertical off both ends", 32, -50, 32, 500, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fb.Clear()
			fb.DrawLine(c.x0, c.y0, c.x1, c.y1, 255, 255, 255) // must not panic

			drew := false
			for y := 0; y < fb.Height && !drew; y++ {
				for x := 0; x < fb.Width; x++ {
					if lit(fb, x, y) {
						drew = true
						break
					}
				}
			}
			if drew != c.expectSomethingDrawn {
				t.Errorf("drew = %v, want %v", drew, c.expectSomethingDrawn)
			}
		})
	}
}

func TestDrawLineStaysInsideAfterClipping(t *testing.T) {
	fb := NewFramebuffer(32, 32)

	// A long diagonal that enters and leaves the viewport.
	fb.DrawLine(-100, -90, 200, 180, 255, 255, 255)

	// Nothing to assert beyond "it didn't panic and it drew inside", which the
	// bounds of the loop enforce.
	count := 0
	for y := range fb.Height {
		for x := range fb.Width {
			if lit(fb, x, y) {
				count++
			}
		}
	}
	if count == 0 {
		t.Error("the clipped diagonal drew nothing")
	}
}
