package geometry

type Vec4 struct {
	X, Y, Z, W float64
}

func (v Vec4) Vec3() Vec3 {
	if v.W != 0 && v.W != 1 {
		inv := 1 / v.W

		return Vec3{
			X: v.X * inv,
			Y: v.Y * inv,
			Z: v.Z * inv,
		}
	}

	return Vec3{
		X: v.X,
		Y: v.Y,
		Z: v.Z,
	}
}

func (v Vec4) Vec3Dir() Vec3 {
	return Vec3{
		X: v.X,
		Y: v.Y,
		Z: v.Z,
	}
}

func (v Vec4) Add(a Vec4) Vec4 {
	return Vec4{
		X: v.X + a.X,
		Y: v.Y + a.Y,
		Z: v.Z + a.Z,
		W: v.W + a.W,
	}
}

func (v Vec4) Sub(a Vec4) Vec4 {
	return Vec4{
		X: v.X - a.X,
		Y: v.Y - a.Y,
		Z: v.Z - a.Z,
		W: v.W - a.W,
	}
}

func (v Vec4) MulScalar(k float64) Vec4 {
	return Vec4{
		X: v.X * k,
		Y: v.Y * k,
		Z: v.Z * k,
		W: v.W * k,
	}
}

func Lerp(a, b Vec4, t float64) Vec4 {
	return a.Add(b.Sub(a).MulScalar(t))
}
