package render

import (
	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/scene"
)

type Point struct {
	X, Y int
}

func RenderMesh(fb *Framebuffer, vp Viewport, m *scene.Mesh, mvp geometry.Mat4) {
	for i, face := range m.Faces {
		a := mvp.MulVec4(m.Vertices[face[0]].Point())
		b := mvp.MulVec4(m.Vertices[face[1]].Point())
		c := mvp.MulVec4(m.Vertices[face[2]].Point())

		ax, ay, az := vp.ToScreen(a)
		bx, by, bz := vp.ToScreen(b)
		cx, cy, cz := vp.ToScreen(c)

		fcr, fcg, fcb := faceColor(i)

		fb.DrawTriangle(ax, ay, az, bx, by, bz, cx, cy, cz, fcr, fcg, fcb)
	}
}

func faceColor(i int) (uint8, uint8, uint8) {
    h := uint32(i)*2654435761 // Knuth's multiplicative hash
    // return uint8(h>>16) | 64, uint8(h>>8) | 64, uint8(h) | 64
    return uint8(h>>16) | 16, uint8(h>>8) | 16, uint8(h) | 16
}
