package geometry

import "math"

type Vec2 struct {
	X, Y float64
}

func (v Vec2) Rotate(degrees float64) Vec2 {
	theta := degrees * math.Pi / 180
	c, s := math.Cos(theta), math.Sin(theta)

	return Vec2{
	    X: v.X*c - v.Y*s,
	    Y: v.X*s + v.Y*c,
	}
}

func (v Vec2) Scale(k float64) Vec2 {
	return Vec2{
		X: v.X * k,
		Y: v.Y * k,
	}
}

func (v Vec2) Divide(a Vec2) Vec2 {
	return Vec2{
		X: v.X / a.X,
		Y: v.Y / a.Y,
	}
}

func (v Vec2) Add(a Vec2) Vec2 {
	return Vec2{
		X: v.X + a.X,
		Y: v.Y + a.Y,
	}
}

func (v Vec2) Sub(a Vec2) Vec2 {
	return Vec2{
		X: v.X - a.X,
		Y: v.Y - a.Y,
	}
}
