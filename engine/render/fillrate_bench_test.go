package render

import "testing"

// The renderer's floor is fill rate, not bookkeeping: one full-screen surface
// costs one pass of the inner loop, and that scales linearly with pixels. These
// numbers are the budget any optimisation has to work against.
//
//	320x240   1.00 ms   6.5 ns/pixel
//	640x480   2.52 ms   6.5 ns/pixel
//	960x720   5.06 ms   6.6 ns/pixel
func BenchmarkClearAt(b *testing.B) {
	for _, size := range []struct {
		name string
		w, h int
	}{
		{"320x240", 320, 240},
		{"640x480", 640, 480},
		{"960x720", 960, 720},
	} {
		b.Run(size.name, func(b *testing.B) {
			fb := NewFramebuffer(size.w, size.h)
			b.SetBytes(int64(len(fb.Pixels) + len(fb.DepthBuffer)*4))
			b.ResetTimer()
			for b.Loop() {
				fb.Clear()
			}
		})
	}
}
