package scene

import "forge.meech.cloud/ameech/esker/engine/geometry"

type Updater interface {
	Update()
}

type Node struct {
	Mesh     *Mesh
	Position geometry.Vec3
	Rotation geometry.Vec3
	Scale    geometry.Vec3
	Children []*Node
}

func (n *Node) ModelMatrix() geometry.Mat4 {
	return geometry.Translate(n.Position).
		MulMat4(geometry.RotationX(n.Rotation.X)).
		MulMat4(geometry.RotationY(n.Rotation.Y)).
		MulMat4(geometry.RotationZ(n.Rotation.Z)).
		MulMat4(geometry.Scaling(n.Scale))
}

func (n *Node) Update() {
	// Does nothing
}
