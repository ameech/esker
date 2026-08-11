package scene

import "forge.meech.cloud/ameech/esker/geometry"

type Plane struct {
	Normal geometry.Vec3
	D float64
}

type Level struct {
	Nodes []Node
	Planes []Plane
}

func (l *Level) GeneratePlanes() {
	l.Planes = nil
	for i := range l.Nodes {
		n := l.Nodes[i]
		model := n.ModelMatrix()

		for _, face := range n.Mesh.Faces {
   			v0 := model.MulVec4(n.Mesh.Vertices[face[0]].Point()).Vec3()
            v1 := model.MulVec4(n.Mesh.Vertices[face[1]].Point()).Vec3()
            v2 := model.MulVec4(n.Mesh.Vertices[face[2]].Point()).Vec3()

 			normal := v1.Sub(v0).Cross(v2.Sub(v0)).Normalize()
            l.Planes = append(l.Planes, Plane{
                Normal: normal,
                D:      normal.Dot(v0),
            })
		}
	}
}

func (l *Level) Resolve(pos geometry.Vec3, radius float64) (geometry.Vec3, bool) {
	grounded := false
	for range 4 {
		for _, p := range l.Planes {
			dist := p.Normal.Dot(pos) - p.D

			if dist < radius {
				pos = pos.Add(p.Normal.MulScalar(radius - dist))

				if p.Normal.Y > 0.7 {
			    	grounded = true
				}
			}
		}
	}


	return pos, grounded
}
