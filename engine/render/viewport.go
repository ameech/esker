package render

import (
	"math"

	"forge.meech.cloud/ameech/esker/engine/geometry"
)

type Viewport struct {
	Width, Height int
	Scale         float64 // pixels per world unit
}

type ScreenVertex struct {
	X, Y   int
	InvW   float64
	UVW    geometry.Vec2 // uv/w
	LightW float64       // light/w
}

func NewViewport(fb *Framebuffer, halfExtent float64) Viewport {
	w, h := float64(fb.Width), float64(fb.Height)

	return Viewport{
		Width:  fb.Width,
		Height: fb.Height,
		Scale:  math.Min(w, h) / 2 / halfExtent,
	}
}

func (vp Viewport) ToScreen(v ClipVertex) ScreenVertex {
	invW := 1 / v.Position.W
	ndcX := v.Position.X * invW
	ndcY := v.Position.Y * invW

	sx := float64(vp.Width)/2 + ndcX*vp.Scale
	sy := float64(vp.Height)/2 - ndcY*vp.Scale

	// return int(sx), int(sy), invW, v.UV.MulScalar(invW)
	// Light is divided through by w for the same reason the UVs are: linear
	// interpolation in screen space is not linear across a perspective surface,
	// and a long floor viewed at a grazing angle is exactly where that shows.
	return ScreenVertex{
		X:      int(sx),
		Y:      int(sy),
		InvW:   invW,
		UVW:    v.UV.Scale(invW),
		LightW: v.Light * invW,
	}
}
