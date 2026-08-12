package geometry

import "math"

func RotationZ(theta float64) Mat4 {
	c, s := math.Cos(theta), math.Sin(theta)

	return Mat4{
		{c, -s, 0, 0},
		{s, c, 0, 0},
		{0, 0, 1, 0},
		{0, 0, 0, 1},
	}
}

func RotationX(theta float64) Mat4 {
	c, s := math.Cos(theta), math.Sin(theta)
	return Mat4{
		{1, 0, 0, 0},
		{0, c, -s, 0},
		{0, s, c, 0},
		{0, 0, 0, 1},
	}
}

func RotationY(theta float64) Mat4 {
	c, s := math.Cos(theta), math.Sin(theta)
	return Mat4{
		{c, 0, s, 0},
		{0, 1, 0, 0},
		{-s, 0, c, 0},
		{0, 0, 0, 1},
	}
}

func Perspective(d float64) Mat4 {
	return Mat4{
		{d, 0, 0, 0},
		{0, d, 0, 0},
		{0, 0, 1, 0},
		{0, 0, -1, 0},
	}
}

func Translate(v Vec3) Mat4 {
	return Mat4{
		{1, 0, 0, v.X},
		{0, 1, 0, v.Y},
		{0, 0, 1, v.Z},
		{0, 0, 0, 1},
	}
}

func Scaling(k Vec3) Mat4 {
	return Mat4{
		{k.X, 0, 0, 0},
		{0, k.Y, 0, 0},
		{0, 0, k.Z, 0},
		{0, 0, 0, 1},
	}
}

func ScalarLerp(a, b, t float64) float64 {
	return a + ((b - a) * t)
}
