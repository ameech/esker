package scene

import (
	"testing"

	"forge.meech.cloud/ameech/esker/engine/geometry"
)

// box builds a collider for an axis-aligned box, with outward normals — the
// same convention GenerateColliders produces from brush faces.
func box(min, max geometry.Vec3) Collider {
	return Collider{Planes: []Plane{
		{Normal: geometry.Vec3{X: 1}, D: max.X},
		{Normal: geometry.Vec3{X: -1}, D: -min.X},
		{Normal: geometry.Vec3{Y: 1}, D: max.Y},
		{Normal: geometry.Vec3{Y: -1}, D: -min.Y},
		{Normal: geometry.Vec3{Z: 1}, D: max.Z},
		{Normal: geometry.Vec3{Z: -1}, D: -min.Z},
	}}
}

func TestSegmentBlocked(t *testing.T) {
	// A wall standing between x=-1 and x=1, spanning y and z.
	wall := box(
		geometry.Vec3{X: -1, Y: -10, Z: -10},
		geometry.Vec3{X: 1, Y: 10, Z: 10},
	)
	level := &Level{Colliders: []Collider{wall}}

	cases := []struct {
		name    string
		a, b    geometry.Vec3
		blocked bool
	}{
		{
			name: "straight through the wall",
			a:    geometry.Vec3{X: -5}, b: geometry.Vec3{X: 5},
			blocked: true,
		},
		{
			name: "parallel to the wall, clear of it",
			a:    geometry.Vec3{X: 5, Z: -5}, b: geometry.Vec3{X: 5, Z: 5},
			blocked: false,
		},
		{
			name: "stops short of the wall",
			a:    geometry.Vec3{X: -5}, b: geometry.Vec3{X: -2},
			blocked: false,
		},
		{
			name: "starts past the wall, moves away",
			a:    geometry.Vec3{X: 2}, b: geometry.Vec3{X: 8},
			blocked: false,
		},
		{
			name: "around the end of the wall",
			a:    geometry.Vec3{X: -5, Y: 20}, b: geometry.Vec3{X: 5, Y: 20},
			blocked: false,
		},
		{
			name: "degenerate: both ends inside the wall",
			a:    geometry.Vec3{}, b: geometry.Vec3{},
			blocked: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := level.SegmentBlocked(c.a, c.b); got != c.blocked {
				t.Errorf("SegmentBlocked(%v, %v) = %v, want %v", c.a, c.b, got, c.blocked)
			}
		})
	}
}

func TestSegmentBlockedIsSymmetric(t *testing.T) {
	level := &Level{Colliders: []Collider{
		box(geometry.Vec3{X: -1, Y: -1, Z: -1}, geometry.Vec3{X: 1, Y: 1, Z: 1}),
	}}

	a := geometry.Vec3{X: -4, Y: 0.5}
	b := geometry.Vec3{X: 4, Y: 0.5}

	if level.SegmentBlocked(a, b) != level.SegmentBlocked(b, a) {
		t.Error("sight is not symmetric; a can see b but b cannot see a")
	}
}

func TestEmptyLevelBlocksNothing(t *testing.T) {
	level := &Level{}
	if level.SegmentBlocked(geometry.Vec3{X: -100}, geometry.Vec3{X: 100}) {
		t.Error("a level with no colliders blocked sight")
	}
}
