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

func (v Vec4) Vec3Dir() Vec3 {{
	return Vec3{
		X: v.X,
		Y: v.Y,
		Z: v.Z,
	}
}}
