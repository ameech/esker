package render

import (
	"hash/fnv"

	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/scene"
)

const ambient = 0.15

type Point struct {
	X, Y int
}

func RenderMesh(
	fb *Framebuffer,
	vp Viewport,
	m *scene.Mesh,
	model, mvp geometry.Mat4,
	lights []scene.Light,
	near float64,
) {
	for i, face := range m.Faces {
		v0 := m.Vertices[face[0]]
		v1 := m.Vertices[face[1]]
		v2 := m.Vertices[face[2]]

		// world-space normal
		e1 := v1.Sub(v0)
		e2 := v2.Sub(v0)
		n := model.MulVec4(e1.Cross(e2).Dir()).Vec3Dir().Normalize()

		center := model.MulVec4(v0.Add(v1).Add(v2).MulScalar(1.0/3).Point()).Vec3()

		intensity := 0.0
		for _, l := range lights {
			toLight := l.Position.Sub(center)

			// No need to deal with lights too far away
			// Inlining length squared to optimize slightly
			distSq := toLight.X * toLight.X + toLight.Y * toLight.Y + toLight.Z * toLight.Z
			if distSq > l.BrightnessSquared {
				continue
			}

			dist := toLight.Length()
			intensity += max(0, n.Dot(toLight.Normalize())) * falloff(dist, l.Brightness)
		}

		intensity = min(1, intensity)

		shade := func(c uint8) uint8 {
		    v := float64(c) * (ambient + 0.85*intensity)
		    if v > 255 {
		        v = 255
		    }
		    return uint8(v)
		}

		a := mvp.MulVec4(v0.Point())
		b := mvp.MulVec4(v1.Point())
		c := mvp.MulVec4(v2.Point())

		fcr, fcg, fcb := faceColor(i)
		if len(m.Textures) > 0 {
			fcr, fcg, fcb = faceColor(nameHash(m.Textures[i]))
		}

		for _, tri := range clipNear(a, b, c, near) {
			ax, ay, az := vp.ToScreen(tri[0])
			bx, by, bz := vp.ToScreen(tri[1])
			cx, cy, cz := vp.ToScreen(tri[2])

			fb.DrawTriangle(ax, ay, az, bx, by, bz, cx, cy, cz, shade(fcr), shade(fcg), shade(fcb))
		}
	}
}

func falloff(distance, brightness float64) float64 {
	return max(0, (brightness-distance)/brightness)
}

func faceColor(i int) (uint8, uint8, uint8) {
    h := uint32(i)*2654435761 // Knuth's multiplicative hash
    return uint8(h>>16)/2 + 64, uint8(h>>8)/2 + 64, uint8(h)/2 + 64
}

func clipNear(a, b, c geometry.Vec4, near float64) [][3]geometry.Vec4 {
	v := [3]geometry.Vec4{a, b, c}
	inside := [3]bool{a.W > near, b.W > near, c.W > near}

	rotate := func() {
	    v = [3]geometry.Vec4{v[1], v[2], v[0]}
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
			return [][3]geometry.Vec4{{a, b, c}}
		case 1:
			for !inside[0] {
				rotate()
			}

			t1 := (near - v[0].W) / (v[1].W - v[0].W)
			t2 := (near - v[0].W) / (v[2].W - v[0].W)

			return [][3]geometry.Vec4{
				{
					v[0],
					geometry.Lerp(v[0], v[1], t1),
					geometry.Lerp(v[0], v[2], t2),
				},
			}
		case 2:
			for inside[0] {
				rotate()
			}

			t1 := (near - v[0].W) / (v[1].W - v[0].W)
			t2 := (near - v[0].W) / (v[2].W - v[0].W)

			p1 := geometry.Lerp(v[0], v[1], t1)  // crossing on v[0]→v[1]
			p2 := geometry.Lerp(v[0], v[2], t2)  // crossing on v[0]→v[2]

			// Surviving quad has corners: v[1] v[2], p1, p2
			return [][3]geometry.Vec4{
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

func nameHash(s string) int {
	h := fnv.New32a()
	h.Write([]byte(s))
	return int(h.Sum32())
}
