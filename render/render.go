package render

import (
	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/scene"
)

type Point struct {
	X, Y int
}

func RenderWireframe(fb *Framebuffer, vp Viewport, m *scene.Mesh, mvp geometry.Mat4) {
	for _, edge := range m.Edges {
		a := mvp.MulVec4(m.Vertices[edge[0]].Point())
		b := mvp.MulVec4(m.Vertices[edge[1]].Point())
		c := mvp.MulVec4(m.Vertices[edge[2]].Point())

		ax, ay := vp.ToScreen(a.Vec3())
		bx, by := vp.ToScreen(b.Vec3())
		cx, cy := vp.ToScreen(c.Vec3())

		// fb.DrawLine(ax, ay, bx, by, 0, 255, 0)
		// fb.DrawWireTriangle(ax, ay, bx, by, cx, cy, 0, 255, 0)
		fb.DrawTriangle(ax, ay, bx, by, cx, cy, 0, 255, 0)
	}
}
