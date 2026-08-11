package scene

import "forge.meech.cloud/ameech/esker/geometry"

func NewRoom(w, h, d float64) Mesh {
	hw, hh, hd := w/2, h/2, d/2

	return Mesh{
		Vertices: []geometry.Vec3{
		    {-hw, -hh, -hd}, // 0
		    { hw, -hh, -hd}, // 1
		    { hw,  hh, -hd}, // 2
		    {-hw,  hh, -hd}, // 3
		    {-hw, -hh,  hd}, // 4
		    { hw, -hh,  hd}, // 5
		    { hw,  hh,  hd}, // 6
		    {-hw,  hh,  hd}, // 7
		},
		Faces: [][3]int{
			{0, 1, 2}, {0, 2, 3}, // Left Wall
			{0, 4, 1}, {4, 5, 1}, // Floor
			{6, 5, 4}, {7, 6, 4}, // Right wall
			{2, 6, 7}, {3, 2, 7}, // Ceiling
			{5, 2, 1}, {5, 6, 2}, // Front wall
			{3, 7, 4}, {0, 3, 4}, // Back wall
		},
		Groups: []int{
			0, 0,
			1, 1,
			2, 2,
			3, 3,
			4, 4,
			5, 5,
		},
	}
}
