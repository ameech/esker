package render

import (
	"hash/fnv"
	"math"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/scene"
)

type Point struct {
	X, Y int
}

type ClipVertex struct {
	Position geometry.Vec4
	UV       geometry.Vec2

	// Light is this vertex's illumination, interpolated across the triangle by
	// the rasterizer. Evaluating light per VERTEX rather than per face is what
	// makes a large brush shade smoothly: a floor lit from one corner used to
	// get a single intensity for the whole polygon, so the lighting was as
	// coarse as the geometry.
	Light float64
}

func RenderMesh(
	fb *Framebuffer,
	vp Viewport,
	m *scene.Mesh,
	model, mvp geometry.Mat4,
	lights []scene.Light,
	near float64,
	ambient float64,
) {
	for i, face := range m.Faces {
		v0 := m.Vertices[face[0]]
		v1 := m.Vertices[face[1]]
		v2 := m.Vertices[face[2]]

		// world-space normal
		e1 := v1.Sub(v0)
		e2 := v2.Sub(v0)
		n := model.MulVec4(e1.Cross(e2).Dir()).Vec3Dir().Normalize()

		// One light value per vertex, interpolated across the face by the
		// rasterizer. The normal is still the FACE normal — brush geometry has
		// genuinely hard edges, and averaging normals at a corner would round
		// off a wall. What varies across the surface is distance and direction
		// to each light, and that is what was being thrown away.
		w0 := model.MulVec4(v0.Point()).Vec3()
		w1 := model.MulVec4(v1.Point()).Vec3()
		w2 := model.MulVec4(v2.Point()).Vec3()

		l0 := lightAt(w0, n, lights)
		l1 := lightAt(w1, n, lights)
		l2 := lightAt(w2, n, lights)

		a := ClipVertex{Position: mvp.MulVec4(v0.Point()), UV: m.UVs[i][0], Light: l0}
		b := ClipVertex{Position: mvp.MulVec4(v1.Point()), UV: m.UVs[i][1], Light: l1}
		c := ClipVertex{Position: mvp.MulVec4(v2.Point()), UV: m.UVs[i][2], Light: l2}

		texture := m.TextureRefs[i]

		for _, tri := range clipNear(a, b, c, near) {
			svA := vp.ToScreen(tri[0])
			svB := vp.ToScreen(tri[1])
			svC := vp.ToScreen(tri[2])

			fb.DrawTriangle(svA, svB, svC, texture, ambient)
		}
	}
}

// lightAt sums every light reaching a point. The caller has already narrowed
// the list to the lights that can touch this node (scene.Level.AssignLights),
// so this loop is short.
func lightAt(pos, normal geometry.Vec3, lights []scene.Light) float64 {
	intensity := 0.0
	for _, l := range lights {
		toLight := l.Position.Sub(pos)

		// Inlining length squared to optimize slightly
		distSq := toLight.X*toLight.X + toLight.Y*toLight.Y + toLight.Z*toLight.Z

		// No need to deal with lights too far away
		if distSq > l.BrightnessSquared {
			continue
		}

		dist := math.Sqrt(distSq)
		intensity += max(0, normal.Dot(toLight.MulScalar(1/dist))) * falloff(dist, l.Brightness)
	}
	return min(1, intensity)
}

func falloff(distance, brightness float64) float64 {
	return max(0, (brightness-distance)/brightness)
}

func faceColor(i int) (uint8, uint8, uint8) {
	h := uint32(i) * 2654435761 // Knuth's multiplicative hash
	return uint8(h>>16)/2 + 64, uint8(h>>8)/2 + 64, uint8(h)/2 + 64
}

func clipNear(a, b, c ClipVertex, near float64) [][3]ClipVertex {
	v := [3]ClipVertex{a, b, c}
	inside := [3]bool{a.Position.W > near, b.Position.W > near, c.Position.W > near}

	rotate := func() {
		v = [3]ClipVertex{v[1], v[2], v[0]}
		inside = [3]bool{inside[1], inside[2], inside[0]}
	}

	count := 0
	for _, in := range inside {
		if in {
			count++
		}
	}

	switch count {
	case 0:
		return nil
	case 3:
		return [][3]ClipVertex{{a, b, c}}
	case 1:
		for !inside[0] {
			rotate()
		}

		t1 := (near - v[0].Position.W) / (v[1].Position.W - v[0].Position.W)
		t2 := (near - v[0].Position.W) / (v[2].Position.W - v[0].Position.W)

		return [][3]ClipVertex{
			{
				v[0],
				lerpVertex(v[0], v[1], t1),
				lerpVertex(v[0], v[2], t2),
			},
		}
	case 2:
		for inside[0] {
			rotate()
		}

		t1 := (near - v[0].Position.W) / (v[1].Position.W - v[0].Position.W)
		t2 := (near - v[0].Position.W) / (v[2].Position.W - v[0].Position.W)

		p1 := lerpVertex(v[0], v[1], t1) // crossing on v[0]→v[1]
		p2 := lerpVertex(v[0], v[2], t2) // crossing on v[0]→v[2]

		// Surviving quad has corners: v[1] v[2], p1, p2
		return [][3]ClipVertex{
			{
				v[1],
				v[2],
				p2,
			},
			{
				v[1],
				p2,
				p1,
			},
		}
	default:
		return nil
	}
}

func lerpVertex(a, b ClipVertex, t float64) ClipVertex {
	return ClipVertex{
		Position: geometry.Lerp(a.Position, b.Position, t),
		UV:       a.UV.Add(b.UV.Sub(a.UV).Scale(t)),
		Light:    a.Light + (b.Light-a.Light)*t,
	}
}

func nameHash(s string) int {
	h := fnv.New32a()
	h.Write([]byte(s))
	return int(h.Sum32())
}
