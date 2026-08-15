package render

import (
	"testing"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/engine/texture"
)

func solidTexture() *texture.Texture {
	return &texture.Texture{Width: 1, Height: 1, Pix: []byte{255, 255, 255, 255}}
}

func litPixels(f *Framebuffer) int {
	n := 0
	for i := 3; i < len(f.Pixels); i += 4 {
		if f.Pixels[i] != 0 {
			n++
		}
	}
	return n
}

// drawBox renders a box through the real RenderMesh path. Each quad is emitted
// in BOTH windings: backface culling would otherwise decide what draws, and a
// culling test that passes because every triangle was back-facing proves
// nothing.
func drawBox(fb *Framebuffer, vp Viewport, mvp geometry.Mat4, min, max geometry.Vec3, tex *texture.Texture) {
	corners := [8]geometry.Vec3{}
	for i := range corners {
		c := min
		if i&1 != 0 {
			c.X = max.X
		}
		if i&2 != 0 {
			c.Y = max.Y
		}
		if i&4 != 0 {
			c.Z = max.Z
		}
		corners[i] = c
	}

	quads := [6][4]int{
		{0, 1, 3, 2}, {4, 5, 7, 6}, // -Z, +Z
		{0, 1, 5, 4}, {2, 3, 7, 6}, // -Y, +Y
		{0, 2, 6, 4}, {1, 3, 7, 5}, // -X, +X
	}

	m := &scene.Mesh{Vertices: corners[:]}
	for _, q := range quads {
		for _, tri := range [][3]int{
			{q[0], q[1], q[2]}, {q[0], q[2], q[3]},
			{q[2], q[1], q[0]}, {q[3], q[2], q[0]}, // reversed winding
		} {
			m.Faces = append(m.Faces, tri)
			m.UVs = append(m.UVs, [3]geometry.Vec2{})
			m.TextureRefs = append(m.TextureRefs, tex)
		}
	}

	RenderMesh(fb, vp, m, geometry.Identity4(), mvp, nil, 0.1, 1.0)
}

// The correctness test above only means something if a box the frustum ACCEPTS
// actually puts pixels on screen.
func TestDrawBoxActuallyDraws(t *testing.T) {
	fb := NewFramebuffer(64, 64)
	vp := NewViewport(fb, 1)
	mvp := geometry.Perspective(1.73)

	min, max := box(geometry.Vec3{Z: -10}, 2)
	drawBox(fb, vp, mvp, min, max, solidTexture())

	if litPixels(fb) == 0 {
		t.Fatal("a box straight ahead drew nothing; the culling test would be vacuous")
	}
}
