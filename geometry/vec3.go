package geometry

type Vec3 struct {
	X, Y, Z float64
}

func (v Vec3) Add(a Vec3) Vec3 {
	return Vec3{
		X: v.X + a.X,
		Y: v.Y + a.Y,
		Z: v.Z + a.Z,
	}
}

func (v Vec3) Negate() Vec3 {
	return Vec3{
		X: -v.X,
		Y: -v.Y,
		Z: -v.Z,
	}
}

func (v Vec3) MulScalar(k float64) Vec3 {
	return Vec3{
		X: v.X * k,
		Y: v.Y * k,
		Z: v.Z * k,
	}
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
