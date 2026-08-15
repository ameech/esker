package render

import (
	"testing"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/engine/texture"
)

// bigQuad is a single wall filling the view, five meters ahead, facing the
// camera. One quad, two triangles — the point being that any variation in its
// shading has to come from interpolation rather than from having lots of
// polygons.
func bigQuad() *scene.Mesh {
	v := []geometry.Vec3{
		{X: -6, Y: -4, Z: -5},
		{X: 6, Y: -4, Z: -5},
		{X: 6, Y: 4, Z: -5},
		{X: -6, Y: 4, Z: -5},
	}
	return &scene.Mesh{
		Vertices: v,
		Faces:    [][3]int{{0, 1, 2}, {0, 2, 3}},
		UVs:      make([][3]geometry.Vec2, 2),
	}
}

func brightnessAt(f *Framebuffer, x, y int) int {
	i := (y*f.Width + x) * 4
	return int(f.Pixels[i]) + int(f.Pixels[i+1]) + int(f.Pixels[i+2])
}

// Lighting used to be evaluated once per face, at its centre, and applied flat
// across the whole polygon. On brush geometry that means a wall is one shade no
// matter where the lamp is — the shading was as coarse as the geometry. Now it
// is evaluated per vertex and interpolated barycentrically, so a light at one
// end of a wall falls off toward the other.
func TestLightingVariesAcrossASingleFace(t *testing.T) {
	fb := NewFramebuffer(128, 128)
	vp := NewViewport(fb, 1)
	mvp := geometry.Perspective(1.73)

	m := bigQuad()
	tex := solidTexture()
	m.TextureRefs = []*texture.Texture{tex, tex}

	// A lamp close to the left edge of the wall.
	lights := []scene.Light{{
		Position:          geometry.Vec3{X: -6, Y: 0, Z: -3},
		Brightness:        14,
		BrightnessSquared: 196,
	}}

	RenderMesh(fb, vp, m, geometry.Identity4(), mvp, lights, 0.1, 0.0)

	left := brightnessAt(fb, 20, 64)
	middle := brightnessAt(fb, 64, 64)
	right := brightnessAt(fb, 108, 64)

	t.Logf("brightness left=%d middle=%d right=%d", left, middle, right)

	if left == 0 {
		t.Fatal("nothing drew near the lamp; the test proves nothing")
	}
	if left <= middle || middle <= right {
		t.Errorf("brightness %d → %d → %d across the wall; it should fall off away from the lamp",
			left, middle, right)
	}
}

// Ambient is the floor: with no lights at all, a surface should still be lit by
// exactly the ambient term. This also pins that ambient is threaded through from
// the caller rather than being a constant buried in the rasterizer, which is
// what made (tune 'ambient ...) do nothing.
func TestAmbientIsAppliedAndPassedThrough(t *testing.T) {
	fb := NewFramebuffer(64, 64)
	vp := NewViewport(fb, 1)
	mvp := geometry.Perspective(1.73)

	m := bigQuad()
	tex := solidTexture()
	m.TextureRefs = []*texture.Texture{tex, tex}

	dark := 0.1
	RenderMesh(fb, vp, m, geometry.Identity4(), mvp, nil, 0.1, dark)
	dim := brightnessAt(fb, 32, 32)

	fb.Clear()
	RenderMesh(fb, vp, m, geometry.Identity4(), mvp, nil, 0.1, 0.9)
	bright := brightnessAt(fb, 32, 32)

	t.Logf("ambient %.1f -> %d, ambient 0.9 -> %d", dark, dim, bright)
	if bright <= dim {
		t.Errorf("raising ambient from %.1f to 0.9 did not brighten the surface (%d vs %d)",
			dark, dim, bright)
	}
}
