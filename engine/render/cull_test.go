package render

import (
	"testing"

	"forge.meech.cloud/ameech/esker/engine/geometry"
)

func testFrustum() (Frustum, geometry.Mat4) {
	fb := NewFramebuffer(640, 480)
	vp := NewViewport(fb, 1)
	// Camera at the origin looking down -Z.
	return NewFrustum(vp, 0.1), geometry.Perspective(1.73)
}

func box(center geometry.Vec3, half float64) (geometry.Vec3, geometry.Vec3) {
	h := geometry.Vec3{X: half, Y: half, Z: half}
	return center.Sub(h), center.Add(h)
}

func TestBoxVisibility(t *testing.T) {
	f, mvp := testFrustum()

	cases := []struct {
		name    string
		center  geometry.Vec3
		half    float64
		visible bool
	}{
		{"straight ahead", geometry.Vec3{Z: -10}, 1, true},
		{"directly behind", geometry.Vec3{Z: 10}, 1, false},
		{"far off to the left", geometry.Vec3{X: -500, Z: -10}, 1, false},
		{"far off to the right", geometry.Vec3{X: 500, Z: -10}, 1, false},
		{"far above", geometry.Vec3{Y: 500, Z: -10}, 1, false},
		{"far below", geometry.Vec3{Y: -500, Z: -10}, 1, false},
		{"very far ahead", geometry.Vec3{Z: -5000}, 10, true}, // no far plane
		{"straddling the eye", geometry.Vec3{}, 5, true},
		{"just off the left edge but huge", geometry.Vec3{X: -20, Z: -10}, 30, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			min, max := box(c.center, c.half)
			if got := f.BoxVisible(mvp, min, max); got != c.visible {
				t.Errorf("BoxVisible = %v, want %v", got, c.visible)
			}
		})
	}
}

// Culling is only allowed to be wrong in one direction. Anything it rejects must
// genuinely draw nothing — a false rejection is a hole in the world, which is
// far worse than the wasted work of a false acceptance.
//
// This walks a grid of boxes, and for every one the frustum rejects, renders it
// and asserts the framebuffer stayed empty.
func TestCullingNeverRejectsSomethingThatWouldDraw(t *testing.T) {
	fb := NewFramebuffer(64, 64)
	vp := NewViewport(fb, 1)
	f := NewFrustum(vp, 0.1)
	mvp := geometry.Perspective(1.73)

	tex := solidTexture()

	rejected, checked := 0, 0
	for x := -30.0; x <= 30; x += 2.5 {
		for y := -30.0; y <= 30; y += 2.5 {
			for z := -30.0; z <= 30; z += 2.5 {
				min, max := box(geometry.Vec3{X: x, Y: y, Z: z}, 1)
				checked++
				if f.BoxVisible(mvp, min, max) {
					continue
				}
				rejected++

				fb.Clear()
				drawBox(fb, vp, mvp, min, max, tex)
				if n := litPixels(fb); n != 0 {
					t.Fatalf("box at (%.1f %.1f %.1f) was culled but drew %d pixels",
						x, y, z, n)
				}
			}
		}
	}

	t.Logf("rejected %d of %d boxes", rejected, checked)
	if rejected == 0 {
		t.Error("nothing was culled; the test proves nothing")
	}
}
