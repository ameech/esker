package render

import "forge.meech.cloud/ameech/esker/engine/geometry"

// Frustum culling: throwing away whole objects before transforming or
// rasterizing them.
//
// This is a different job from the near-plane clipping in clipNear. That one
// repairs individual triangles straddling the eye plane, which is a correctness
// problem — a vertex behind the eye has a negative W and projects to the wrong
// side of the screen. Culling is purely about not doing work: on a real map most
// brushes are behind you or off to the side, and every one of them was being
// transformed and rasterized.
//
// The test is done in CLIP space, on the eight corners of a bounding box, which
// avoids ever dividing by W. That matters because a box straddling the eye plane
// has corners with W of both signs, and the perspective divide is meaningless
// for those.

// Frustum holds the visible extent of a viewport in clip space.
//
// This projection is not the textbook one: Perspective(d) leaves W = -z with no
// far plane, and the viewport maps NDC to pixels through its own scale. So the
// visible range is |x| <= ax*w rather than the usual |x| <= w, and ax comes from
// the viewport rather than the matrix.
type Frustum struct {
	ax, ay float64
	near   float64
}

// cullMargin widens the frustum by a few pixels so that the culler is strictly
// more permissive than the rasterizer.
//
// It has to be. ToScreen converts with int(), which truncates TOWARD ZERO, so a
// point at x = -0.06 lands on column 0 and draws — geometry marginally outside
// the left edge still puts pixels on screen. A culler computed from the exact
// viewport bounds rejects those, and a wrongly rejected brush is a hole in the
// world. Erring wide costs a few brushes of wasted work.
const cullMargin = 4.0

func NewFrustum(vp Viewport, near float64) Frustum {
	return Frustum{
		ax:   (float64(vp.Width)/2 + cullMargin) / vp.Scale,
		ay:   (float64(vp.Height)/2 + cullMargin) / vp.Scale,
		near: near,
	}
}

// BoxVisible reports whether an axis-aligned box might be on screen once
// transformed by mvp. It errs toward true: a box that is rejected is definitely
// invisible, but a box that is kept is not necessarily visible.
//
// Each test asks whether ALL eight corners fall outside the SAME boundary. That
// is what makes it sound: each boundary is a linear function of the world
// position, so if every corner is outside one, the whole box is — by convexity,
// no interpolated point can be inside. Testing corners against boundaries
// independently ("this corner is left, that one is below") would wrongly reject
// a box that spans the screen diagonally.
func (f Frustum) BoxVisible(mvp geometry.Mat4, min, max geometry.Vec3) bool {
	var behind, left, right, below, above int

	for i := range 8 {
		p := geometry.Vec3{X: min.X, Y: min.Y, Z: min.Z}
		if i&1 != 0 {
			p.X = max.X
		}
		if i&2 != 0 {
			p.Y = max.Y
		}
		if i&4 != 0 {
			p.Z = max.Z
		}

		v := mvp.MulVec4(p.Point())

		// Visible needs w >= near, and then |x| <= ax*w. Written as x + ax*w < 0
		// the test stays linear in the world position, so it remains valid for
		// the corners with negative w rather than needing a special case.
		if v.W < f.near {
			behind++
		}
		if v.X+f.ax*v.W < 0 {
			left++
		}
		if v.X-f.ax*v.W > 0 {
			right++
		}
		if v.Y+f.ay*v.W < 0 {
			below++
		}
		if v.Y-f.ay*v.W > 0 {
			above++
		}
	}

	return behind < 8 && left < 8 && right < 8 && below < 8 && above < 8
}
