package render

import (
	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/scene"
)

func RenderWireframe(fb *Framebuffer, m *scene.Mesh, mvp geometry.Mat4) {
	for _, edge := range m.Edges {
		v1 := m.Vertices[edge[0]]
		v2 := m.Vertices[edge[1]]

		fb.DrawLine(int(v1.X), int(v1.Y), int(v2.X), int(v2.Y), 0, 255, 0)
	}
}
