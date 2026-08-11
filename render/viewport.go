package render

import (
	"math"

	"forge.meech.cloud/ameech/esker/geometry"
)

type Viewport struct {
	Width, Height int
	Scale         float64 // pixels per world unit
}

func NewViewport(fb *Framebuffer, halfExtent float64) Viewport {
	w, h := float64(fb.Width), float64(fb.Height)

	return Viewport{
		Width:  fb.Width,
		Height: fb.Height,
		Scale:  math.Min(w, h) / 2 / halfExtent,
	}
}

func (vp Viewport) ToScreen(v geometry.Vec4) (int, int, float64) {
    invW := 1 / v.W
    ndcX := v.X * invW
    ndcY := v.Y * invW

    sx := float64(vp.Width)/2 + ndcX*vp.Scale
    sy := float64(vp.Height)/2 - ndcY*vp.Scale

    return int(sx), int(sy), invW
}
