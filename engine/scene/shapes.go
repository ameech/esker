package scene

import (
	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/texture"
)

// Procedurally built meshes, for things that need to be drawn before anyone has
// modelled them. An entity rendered this way is solid, lit and depth-tested —
// unlike the wireframe debug boxes, which ignore depth and draw through walls.
//
// These build a Mesh the same shape the level loader produces: every face needs
// a UV triple and a texture reference, because RenderMesh indexes both per face
// and will panic on a mesh missing either.

// FigureMesh builds a crude standing figure — a body box with a smaller head
// sitting forward of centre, so which way it faces is legible at a glance.
// Origin is at the feet, +Y up, facing -Z, matching the engine's convention for
// everything else.
func FigureMesh(radius, height float64, tex *texture.Texture) *Mesh {
	m := &Mesh{}

	headH := height * 0.25
	bodyH := height - headH

	// Body: full width, from the feet up.
	appendBox(m, tex,
		geometry.Vec3{X: -radius, Y: 0, Z: -radius},
		geometry.Vec3{X: radius, Y: bodyH, Z: radius})

	// Head: narrower, and pushed slightly forward (-Z) so the silhouette reads
	// as facing somewhere.
	hr := radius * 0.55
	appendBox(m, tex,
		geometry.Vec3{X: -hr, Y: bodyH, Z: -radius * 0.9},
		geometry.Vec3{X: hr, Y: height, Z: -radius*0.9 + 2*hr})

	return m
}

// BoxMesh is a plain axis-aligned box, origin at its minimum corner.
func BoxMesh(min, max geometry.Vec3, tex *texture.Texture) *Mesh {
	m := &Mesh{}
	appendBox(m, tex, min, max)
	return m
}

// appendBox adds the twelve triangles of a box.
//
// Winding matters: the rasterizer treats a positive signed area in screen space
// as back-facing and drops it, so a box wound the wrong way is invisible from
// outside and solid from within. These are ordered counter-clockwise seen from
// outside the box, which is what the level geometry uses.
func appendBox(m *Mesh, tex *texture.Texture, min, max geometry.Vec3) {
	base := len(m.Vertices)

	// Corner index bits: 1 = max X, 2 = max Y, 4 = max Z.
	for i := range 8 {
		v := min
		if i&1 != 0 {
			v.X = max.X
		}
		if i&2 != 0 {
			v.Y = max.Y
		}
		if i&4 != 0 {
			v.Z = max.Z
		}
		m.Vertices = append(m.Vertices, v)
	}

	quads := [6][4]int{
		{0, 2, 3, 1}, // -Z
		{5, 7, 6, 4}, // +Z
		{4, 6, 2, 0}, // -X
		{1, 3, 7, 5}, // +X
		{0, 1, 5, 4}, // -Y
		{6, 7, 3, 2}, // +Y
	}

	for _, q := range quads {
		for _, tri := range [][3]int{{q[0], q[1], q[2]}, {q[0], q[2], q[3]}} {
			m.Faces = append(m.Faces, [3]int{base + tri[0], base + tri[1], base + tri[2]})
			m.UVs = append(m.UVs, [3]geometry.Vec2{})
			m.TextureRefs = append(m.TextureRefs, tex)
		}
	}
}
