package geometry

// Mat4 is row-major: m[row][col]. Vectors are columns multiplied on the
// right, so translation lives in the fourth column and A.MulMat4(B)
// applies B first, then A.
type Mat4 [4][4]float64

func Identity4() Mat4 {
	return Mat4{
		{1, 0, 0, 0},
		{0, 1, 0, 0},
		{0, 0, 1, 0},
		{0, 0, 0, 1},
	}
}

func (m Mat4) MulVec4(v Vec4) Vec4 {
	return Vec4{
		X: m[0][0]*v.X + m[0][1]*v.Y + m[0][2]*v.Z + m[0][3]*v.W,
		Y: m[1][0]*v.X + m[1][1]*v.Y + m[1][2]*v.Z + m[1][3]*v.W,
		Z: m[2][0]*v.X + m[2][1]*v.Y + m[2][2]*v.Z + m[2][3]*v.W,
		W: m[3][0]*v.X + m[3][1]*v.Y + m[3][2]*v.Z + m[3][3]*v.W,
	}
}

func (a Mat4) MulMat4(b Mat4) Mat4 {
	var out Mat4
	for i := range 4 {
		for j := range 4 {
			for k := range 4 {
				out[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return out
}

func (m Mat4) MulPoint(v Vec3) Vec3 {
	r := m.MulVec4(Vec4{
		X: v.X,
		Y: v.Y,
		Z: v.Z,
		W: 1,
	})

	return Vec3{
		X: r.X,
		Y: r.Y,
		Z: r.Z,
	}
}
