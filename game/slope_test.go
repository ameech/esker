package game

import (
	"math"
	"testing"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/scene"
)

// ramp is a ~26 degree slope rising toward -Z, sitting on top of floor().
func ramp() scene.Collider {
	n := geometry.Vec3{Y: 0.894, Z: 0.447}.Normalize()
	return scene.Collider{Planes: []scene.Plane{
		{Normal: geometry.Vec3{X: 1}, D: 20},
		{Normal: geometry.Vec3{X: -1}, D: 20},
		{Normal: n, D: 0},
		{Normal: geometry.Vec3{Y: -1}, D: 5},
		{Normal: geometry.Vec3{Z: 1}, D: 20},
		{Normal: geometry.Vec3{Z: -1}, D: 20},
	}}
}

const slopeWalker = `
	(define p (spawn "walker" 0 1 0))
	(define (act dt) (move-and-slide p 0 0 -9))
	(on-tick 'act)
`

// Walking up a slope used to be a stutter: the mover was grounded on 15 frames
// in 90, because "grounded" meant "the level pushed me back this frame" and on a
// ramp you only actually penetrate every few frames. Everything keyed off it —
// friction above all — flickered with it.
func TestWalkingUpASlopeStaysGrounded(t *testing.T) {
	r := newRunner(t, slopeWalker, true)
	r.h.level.Colliders = []scene.Collider{floor(), ramp()}

	airborne := 0
	for range 90 {
		r.step(t)
		if !r.ent.grounded {
			airborne++
		}
	}

	if airborne > 10 {
		t.Errorf("airborne on %d of 90 frames walking up a slope; grounded is flickering", airborne)
	}
	if r.ent.y < 1.5 {
		t.Errorf("y = %.2f: the walker never climbed the ramp", r.ent.y)
	}
}

// The visible half of the same bug: step-up fired against the ramp, launching
// the mover StepHeight into the air and dropping it back, over and over.
func TestWalkingUpASlopeDoesNotHop(t *testing.T) {
	r := newRunner(t, slopeWalker, true)
	r.h.level.Colliders = []scene.Collider{floor(), ramp()}

	r.run(t, 20) // get onto the ramp

	prev := r.ent.y
	worst := 0.0
	for range 60 {
		r.step(t)
		if rise := math.Abs(r.ent.y - prev); rise > worst {
			worst = rise
		}
		prev = r.ent.y
	}

	// Climbing a 26° ramp at 9 m/s is about 0.07 m per frame. A step-up pop is
	// StepHeight, an order of magnitude more.
	if worst > scene.StepHeight/2 {
		t.Errorf("largest single-frame height change was %.3f m (step height is %.2f); "+
			"step-up is firing against the slope", worst, scene.StepHeight)
	}
}

// Speed should be steady up a slope, not sawtoothing between ground and air
// acceleration as grounded flickers.
func TestSlopeSpeedIsSteady(t *testing.T) {
	r := newRunner(t, slopeWalker, true)
	r.h.level.Colliders = []scene.Collider{floor(), ramp()}

	r.run(t, 30)

	slowest, fastest := math.Inf(1), 0.0
	for range 60 {
		r.step(t)
		s := r.speed()
		slowest = math.Min(slowest, s)
		fastest = math.Max(fastest, s)
	}

	if fastest-slowest > 0.5 {
		t.Errorf("speed swung between %.2f and %.2f m/s on a slope", slowest, fastest)
	}
}

// Friction is what stops you when you let go of the key, and it only applies
// when grounded — so on a slope, the grounded flicker read as ice.
func TestReleasingTheKeyStopsYouOnASlope(t *testing.T) {
	r := newRunner(t, `
		(define p (spawn "walker" 0 1 0))
		(define (act dt) (move-and-slide p 0 0 (if (< (frame) 61) -9 0)))
		(on-tick 'act)
	`, true)
	r.h.level.Colliders = []scene.Collider{floor(), ramp()}

	r.run(t, 60)
	if r.speed() < 1 {
		t.Fatalf("the walker never got moving (%.2f m/s); the test proves nothing", r.speed())
	}

	r.run(t, 120) // two seconds with no input

	if s := r.speed(); s > 0.5 {
		t.Errorf("still sliding at %.2f m/s two seconds after input stopped", s)
	}
}
