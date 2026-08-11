package render

import (
	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/scene"
)

type Point struct {
	X, Y int
}

func RenderMesh(
	fb *Framebuffer,
	vp Viewport,
	m *scene.Mesh,
	model, mvp geometry.Mat4,
	light geometry.Vec3,
) {
	for i, face := range m.Faces {
		v0 := m.Vertices[face[0]]
		v1 := m.Vertices[face[1]]
		v2 := m.Vertices[face[2]]

		// world-space normal
		e1 := v1.Sub(v0)
		e2 := v2.Sub(v0)
		n := model.MulVec4(e1.Cross(e2).Dir()).Vec3Dir().Normalize()

		intensity := max(0, n.Dot(light.Negate()))

		shade := func(c uint8) uint8 {
			return uint8(float64(c) * (0.15 + 0.85 * intensity))
		}

		a := mvp.MulVec4(v0.Point())
		b := mvp.MulVec4(v1.Point())
		c := mvp.MulVec4(v2.Point())

		ax, ay, az := vp.ToScreen(a)
		bx, by, bz := vp.ToScreen(b)
		cx, cy, cz := vp.ToScreen(c)

		fcr, fcg, fcb := faceColor(i)

		fb.DrawTriangle(ax, ay, az, bx, by, bz, cx, cy, cz, shade(fcr), shade(fcg), shade(fcb))
	}
}

func faceColor(i int) (uint8, uint8, uint8) {
	return 128, 128, 128
    // h := uint32(i)*2654435761 // Knuth's multiplicative hash
    // // return uint8(h>>16) | 64, uint8(h>>8) | 64, uint8(h) | 64
    // return uint8(h>>16) | 16, uint8(h>>8) | 16, uint8(h) | 16
}
