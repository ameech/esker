package scene

import (
	"math"

	"forge.meech.cloud/ameech/esker/geometry"
)

type Camera struct {
	Node
	Perspective float64
}

func (c *Camera) ViewMatrix() geometry.Mat4 {
	return geometry.RotationX(-c.Rotation.X).
        MulMat4(geometry.RotationY(-c.Rotation.Y)).
        MulMat4(geometry.Translate(c.Position.Negate()))
}

func (c *Camera) Pitch(delta float64) {
    c.Rotation.X = max(-math.Pi/2, min(math.Pi/2, c.Rotation.X-delta))
}
