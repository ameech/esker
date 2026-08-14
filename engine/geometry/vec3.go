package geometry

import "math"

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

func (v Vec3) Sub(a Vec3) Vec3 {
	return Vec3{
		X: v.X - a.X,
		Y: v.Y - a.Y,
		Z: v.Z - a.Z,
	}
}

func (v Vec3) Cross(a Vec3) Vec3 {
	return Vec3{
		X: v.Y*a.Z - v.Z*a.Y,
		Y: -(v.X * a.Z - v.Z * a.X),
		Z: v.X * a.Y - v.Y * a.X,
	}
}

func (v Vec3) Dot(a Vec3) float64 {
	return v.X * a.X + v.Y * a.Y + v.Z * a.Z
}

func (v Vec3) Normalize() Vec3 {
	magnitude := math.Sqrt((v.X * v.X) + (v.Y * v.Y) + (v.Z * v.Z))

	if magnitude == 0 {
		return Vec3{}
	}

	return Vec3{
		X: v.X / magnitude,
		Y: v.Y / magnitude,
		Z: v.Z / magnitude,
	}
}

func (v Vec3) Negate() Vec3 {
	return Vec3{
		X: -v.X,
		Y: -v.Y,
		Z: -v.Z,
	}
}

func (v Vec3) Length() float64 {
	return math.Sqrt(v.LengthSquared())
}

func (v Vec3) LengthSquared() float64 {
	return v.X * v.X + v.Y * v.Y + v.Z * v.Z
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
