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

	// Min and Max bound the node in WORLD space, for frustum culling. Computed
	// by Level.GenerateColliders, which already transforms every vertex.
	// HasBounds distinguishes "not computed yet" from a zero-sized node.
	Min, Max  geometry.Vec3
	HasBounds bool

	// Lights are the level lights that can reach this node, resolved once at
	// load. The renderer used to walk every light in the map for every face —
	// on jrbase1 that is 198 lights against ~14k faces a frame, and almost all
	// of them fail the same distance test every time.
	Lights []Light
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
