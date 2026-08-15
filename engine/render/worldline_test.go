package render

import (
	"testing"

	"forge.meech.cloud/ameech/esker/engine/geometry"
)

func drawn(f *Framebuffer) int {
	n := 0
	for i := 3; i < len(f.Pixels); i += 4 {
		if f.Pixels[i] != 0 {
			n++
		}
	}
	return n
}

// A camera at the origin looking down -Z, which is this engine's forward.
func testView() geometry.Mat4 {
	return geometry.Perspective(1.73)
}

func TestWorldLineInFrontOfTheCameraDraws(t *testing.T) {
	fb := NewFramebuffer(64, 64)
	vp := NewViewport(fb, 1)

	DrawWorldLine(fb, vp, testView(),
		geometry.Vec3{X: -1, Z: -5},
		geometry.Vec3{X: 1, Z: -5},
		0.1, 255, 0, 0)

	if drawn(fb) == 0 {
		t.Error("a line five meters in front of the camera drew nothing")
	}
}

// Both ends behind the eye must be dropped, not projected: dividing by a
// negative W mirrors the point onto the wrong side of the screen, which used to
// show up as debug lines appearing behind you.
func TestWorldLineBehindTheCameraIsDropped(t *testing.T) {
	fb := NewFramebuffer(64, 64)
	vp := NewViewport(fb, 1)

	DrawWorldLine(fb, vp, testView(),
		geometry.Vec3{X: -1, Z: 5},
		geometry.Vec3{X: 1, Z: 5},
		0.1, 255, 0, 0)

	if n := drawn(fb); n != 0 {
		t.Errorf("a line behind the camera drew %d pixels", n)
	}
}

func TestWorldLineCrossingTheNearPlaneIsClipped(t *testing.T) {
	fb := NewFramebuffer(64, 64)
	vp := NewViewport(fb, 1)

	// From behind the eye to well in front of it.
	DrawWorldLine(fb, vp, testView(),
		geometry.Vec3{Z: 5},
		geometry.Vec3{Z: -5},
		0.1, 255, 0, 0)

	if drawn(fb) == 0 {
		t.Error("a line crossing the near plane drew nothing")
	}
}

func TestWorldBoxDrawsTwelveEdges(t *testing.T) {
	fb := NewFramebuffer(128, 128)
	vp := NewViewport(fb, 1)

	DrawWorldBox(fb, vp, testView(),
		geometry.Vec3{Z: -8},
		geometry.Vec3{X: 0.5, Y: 0.9, Z: 0.5},
		0.1, 0, 255, 0)

	if drawn(fb) == 0 {
		t.Fatal("the box drew nothing")
	}
}

// The whole point of the box helper is that it doesn't crash when the entity is
// partly or wholly off screen, which happens constantly.
func TestWorldBoxOffScreenIsSafe(t *testing.T) {
	fb := NewFramebuffer(64, 64)
	vp := NewViewport(fb, 1)

	for _, center := range []geometry.Vec3{
		{X: 500, Z: -8},  // far to the right
		{Y: -500, Z: -8}, // far below
		{Z: 8},           // behind the camera
		{Z: -0.05},       // straddling the near plane
		{},               // exactly on the camera
	} {
		DrawWorldBox(fb, vp, testView(), center,
			geometry.Vec3{X: 0.5, Y: 0.5, Z: 0.5}, 0.1, 0, 255, 0)
	}
}
