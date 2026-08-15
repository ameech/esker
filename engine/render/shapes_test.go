package render

import (
	"testing"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/engine/texture"
)

// A box wound the wrong way is invisible from outside and solid from inside,
// and backface culling makes that failure silent — nothing errors, the entity
// simply never appears. So the winding gets its own test.
func TestFigureMeshIsVisibleFromOutside(t *testing.T) {
	fb := NewFramebuffer(128, 128)
	vp := NewViewport(fb, 1)
	mvp := geometry.Perspective(1.73)

	m := scene.FigureMesh(0.5, 1.8, texture.Solid(255, 255, 255))

	// Standing four meters ahead, a little below the eye.
	model := geometry.Translate(geometry.Vec3{Y: -1, Z: -4})
	RenderMesh(fb, vp, m, model, mvp.MulMat4(model), nil, 0.1, 1.0)

	if n := litPixels(fb); n == 0 {
		t.Fatal("the figure drew nothing; its faces are wound inside out")
	} else {
		t.Logf("%d pixels", n)
	}
}

// Seen from every side, a solid box should always present a face.
func TestFigureMeshIsVisibleFromEverySide(t *testing.T) {
	for _, yaw := range []float64{0, 1.5708, 3.1416, 4.7124} {
		fb := NewFramebuffer(96, 96)
		vp := NewViewport(fb, 1)
		mvp := geometry.Perspective(1.73)

		m := scene.FigureMesh(0.5, 1.8, texture.Solid(255, 255, 255))
		model := geometry.Translate(geometry.Vec3{Y: -1, Z: -4}).
			MulMat4(geometry.RotationY(yaw))

		RenderMesh(fb, vp, m, model, mvp.MulMat4(model), nil, 0.1, 1.0)

		if litPixels(fb) == 0 {
			t.Errorf("yaw %.2f: nothing drew", yaw)
		}
	}
}

// The point of a real mesh over the wireframe debug box: it participates in the
// depth buffer, so a wall in front of it hides it.
func TestFigureIsOccludedByGeometryInFront(t *testing.T) {
	fb := NewFramebuffer(96, 96)
	vp := NewViewport(fb, 1)
	mvp := geometry.Perspective(1.73)
	tex := texture.Solid(255, 255, 255)

	figure := scene.FigureMesh(0.5, 1.8, tex)
	figureModel := geometry.Translate(geometry.Vec3{Y: -1, Z: -8})

	// A wall between the camera and the figure, wide enough to cover it.
	wall := scene.BoxMesh(
		geometry.Vec3{X: -8, Y: -8, Z: -4.5},
		geometry.Vec3{X: 8, Y: 8, Z: -4},
		tex)

	// Wall first, then the figure behind it: the depth test has to reject the
	// figure's pixels even though it is drawn second.
	RenderMesh(fb, vp, wall, geometry.Identity4(), mvp, nil, 0.1, 1.0)
	before := litPixels(fb)

	RenderMesh(fb, vp, figure, figureModel, mvp.MulMat4(figureModel), nil, 0.1, 0.35)
	after := litPixels(fb)

	if before == 0 {
		t.Fatal("the wall drew nothing; the test proves nothing")
	}
	if after != before {
		t.Errorf("%d pixels changed drawing a figure behind a wall; it is not being occluded",
			after-before)
	}
}
