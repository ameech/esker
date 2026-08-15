package render

import "forge.meech.cloud/ameech/esker/engine/geometry"

// World-space line drawing, for things that have a position but no surface:
// script (draw-line ...) output, entity bounds, normals, whatever a debug view
// needs. It shares the projection and near-clip with the triangle path but not
// the depth buffer — debug geometry that hides behind walls is not much use as
// a debug view.

// DrawWorldLine projects a segment through mvp and draws it.
//
// The near clip is the same problem the triangle path has: a vertex behind the
// eye has a negative W, and dividing by it mirrors the point to the wrong side
// of the screen. A segment with one end behind the eye is shortened to the near
// plane; one with both ends behind is dropped.
func DrawWorldLine(fb *Framebuffer, vp Viewport, mvp geometry.Mat4, a, b geometry.Vec3, near float64, cr, cg, cb uint8) {
	pa := ClipVertex{Position: mvp.MulVec4(a.Point())}
	pb := ClipVertex{Position: mvp.MulVec4(b.Point())}

	aIn := pa.Position.W > near
	bIn := pb.Position.W > near

	switch {
	case !aIn && !bIn:
		return
	case !aIn:
		t := (near - pa.Position.W) / (pb.Position.W - pa.Position.W)
		pa = lerpVertex(pa, pb, t)
	case !bIn:
		t := (near - pb.Position.W) / (pa.Position.W - pb.Position.W)
		pb = lerpVertex(pb, pa, t)
	}

	sa := vp.ToScreen(pa)
	sb := vp.ToScreen(pb)
	fb.DrawLine(sa.X, sa.Y, sb.X, sb.Y, cr, cg, cb)
}

// DrawWorldBox outlines an axis-aligned box: 12 edges, no faces. This is what
// an entity looks like until it has a model.
func DrawWorldBox(fb *Framebuffer, vp Viewport, mvp geometry.Mat4, center, half geometry.Vec3, near float64, cr, cg, cb uint8) {
	// Eight corners, indexed so that bit 0 is X, bit 1 is Y, bit 2 is Z. Two
	// corners are joined by an edge exactly when their indices differ in one
	// bit, which is what the loop below tests.
	var corner [8]geometry.Vec3
	for i := range corner {
		c := center
		if i&1 != 0 {
			c.X += half.X
		} else {
			c.X -= half.X
		}
		if i&2 != 0 {
			c.Y += half.Y
		} else {
			c.Y -= half.Y
		}
		if i&4 != 0 {
			c.Z += half.Z
		} else {
			c.Z -= half.Z
		}
		corner[i] = c
	}

	for i := range corner {
		for _, bit := range []int{1, 2, 4} {
			j := i | bit
			if j == i {
				continue // that axis is already at the high corner
			}
			DrawWorldLine(fb, vp, mvp, corner[i], corner[j], near, cr, cg, cb)
		}
	}
}
