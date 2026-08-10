package scene

import "forge.meech.cloud/ameech/esker/geometry"

type Mesh struct {
	Vertices []geometry.Vec3
	Edges    [][2]int
}
