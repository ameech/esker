package scene

import (
	"math"

	"forge.meech.cloud/ameech/esker/geometry"
	"github.com/hajimehoshi/ebiten/v2"
)

const moveSpeed = 0.05

type Camera struct {
	Node
	Perspective float64
	Sensitivity float64

	lastX, lastY int
	initialized bool
}

func (c *Camera) ViewMatrix() geometry.Mat4 {
	return geometry.RotationZ(-c.Rotation.Z).
		MulMat4(geometry.RotationY(-c.Rotation.Y)).
		MulMat4(geometry.RotationX(-c.Rotation.X)).
		MulMat4(geometry.Translate(c.Position.Negate()))
}

func (c *Camera) Forward() geometry.Vec3 {
	d := geometry.RotationY(c.Rotation.Y).MulVec4(geometry.Vec3{Z: -1}.Dir())

	return d.Vec3()
}

func (c *Camera) Left() geometry.Vec3 {
	d := geometry.RotationY(c.Rotation.Y).MulVec4(geometry.Vec3{X: -1}.Dir())

	return d.Vec3()
}

func (c *Camera) Update() {
	// Forward
	if ebiten.IsKeyPressed(ebiten.KeyW) {
		c.Position = c.Position.Add(c.Forward().MulScalar(moveSpeed))
	}

	// Backward
	if ebiten.IsKeyPressed(ebiten.KeyS) {
		c.Position = c.Position.Add(c.Forward().MulScalar(-moveSpeed))
	}

	// Left
	if ebiten.IsKeyPressed(ebiten.KeyA) {
		c.Position = c.Position.Add(c.Left().MulScalar(moveSpeed))
	}

	// Right
	// Should be cross product of forward and world up
	if ebiten.IsKeyPressed(ebiten.KeyD) {
		c.Position = c.Position.Add(c.Left().MulScalar(-moveSpeed))
	}

	x, y := ebiten.CursorPosition()
	if !c.initialized {
		c.lastX, c.lastY = x, y
		c.initialized = true
	}

	dx, dy := x-c.lastX, y-c.lastY
	c.lastX, c.lastY = x, y

	c.Rotation.X -= float64(dy) * c.Sensitivity
	c.Rotation.Y -= float64(dx) * c.Sensitivity

	c.Rotation.X = max(-math.Pi / 2, min(math.Pi / 2, c.Rotation.X))
}
