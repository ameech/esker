package geometry

type Vec3 struct {
	X, Y, Z float64
}

func (v Vec3) Point() Vec4 {
	return Vec4{
		X: v.X,
		Y: v.Y,
		Z: v.Z,
		W: 1,
	}
}

func (v Vec3) Dir() Vec4 {
	return Vec4{
		X: v.X,
		Y: v.Y,
		Z: v.Z,
		W: 0,
	}
}
