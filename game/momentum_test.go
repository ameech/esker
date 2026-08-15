package game

import (
	"math"
	"testing"

	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/esk"
)

// These scripts key off (frame) rather than a flag set over the REPL, so each
// test is a fixed sequence with no goroutine timing in it.

// runner walks forward at a constant wish speed and jumps on frame 61.
const runnerScript = `
	(define p (spawn "runner" 0 0.6 0))
	(define (act dt)
	  (begin
	    (if (= (frame) 61) (set-velocity-y p 12) nil)
	    (move-and-slide p 0 0 -9)))
	(on-tick 'act)
`

// stopper walks for a second, then stops asking to move at all.
const stopperScript = `
	(define p (spawn "stopper" 0 0.6 0))
	(define (act dt)
	  (move-and-slide p 0 0 (if (< (frame) 61) -9 0)))
	(on-tick 'act)
`

type runner struct {
	k     esk.Kernel
	h     *Host
	ent   *hostEntity
	frame uint64
}

func newRunner(t *testing.T, script string, withFloor bool) *runner {
	t.Helper()

	k, h := newTestHost(t, script)
	if withFloor {
		h.level.Colliders = []scene.Collider{floor()}
	}
	return &runner{k: k, h: h, ent: h.entities[0]}
}

// step advances one frame and returns how far the entity moved horizontally.
func (r *runner) step(t *testing.T) float64 {
	t.Helper()

	before := r.ent.z
	const dt = 1.0 / 60.0

	r.frame++
	effects, err := r.k.Tick(&esk.Facts{DT: dt, Frame: r.frame})
	if err != nil {
		t.Fatal(err)
	}
	r.h.ApplyEffects(effects, dt)

	return math.Abs(r.ent.z - before)
}

func (r *runner) run(t *testing.T, frames int) {
	t.Helper()
	for range frames {
		r.step(t)
	}
}

func (r *runner) speed() float64 { return math.Hypot(r.ent.velocity.X, r.ent.velocity.Z) }

// The reported bug: forward movement fell off a cliff the moment you left the
// ground — 0.150 m/frame running, 0.033 airborne, a 4.5x drop — because
// horizontal motion was recomputed from intent every frame with no velocity to
// carry between them. Momentum is the fix, and this is the assertion that says
// so.
func TestSpeedSurvivesAJump(t *testing.T) {
	r := newRunner(t, runnerScript, true)

	r.run(t, 59) // reach a steady run
	grounded := r.step(t)
	if !r.ent.grounded {
		t.Fatal("the runner never settled on the floor")
	}

	r.step(t) // frame 61: takeoff
	if r.ent.grounded {
		t.Fatal("the runner did not leave the ground")
	}

	airborne := r.step(t)

	if ratio := airborne / grounded; ratio < 0.95 {
		t.Errorf("airborne travel %.4f vs grounded %.4f (%.0f%% of running speed); "+
			"momentum is not carrying through the jump",
			airborne, grounded, ratio*100)
	}
}

// Air control must steer without accelerating, or "limited air control" becomes
// "fly wherever you like".
func TestAirControlCannotBuildSpeedFromRest(t *testing.T) {
	r := newRunner(t, runnerScript, false) // no floor: falling throughout

	r.run(t, 59) // stop before the jump frame; it is irrelevant here

	if s := r.speed(); s > scene.DefaultMoveParams().AirWishSpeedCap*1.05 {
		t.Errorf("horizontal speed %.2f m/s from a standing start in mid-air, cap is %.2f; "+
			"air control is accelerating rather than steering", s, scene.DefaultMoveParams().AirWishSpeedCap)
	}
}

// Friction has to actually stop you, or releasing the key leaves you drifting.
func TestFrictionBringsAGroundedMoverToRest(t *testing.T) {
	r := newRunner(t, stopperScript, true)

	r.run(t, 60)
	if r.speed() < 1 {
		t.Fatalf("the mover never got going (%.2f m/s); the test proves nothing", r.speed())
	}

	r.run(t, 120) // two seconds with no input

	if s := r.speed(); s > 0.05 {
		t.Errorf("still drifting at %.3f m/s two seconds after input stopped", s)
	}
}

// Running speed should settle at the wish speed rather than overshooting it.
func TestGroundSpeedConvergesOnTheWishSpeed(t *testing.T) {
	r := newRunner(t, runnerScript, true)

	r.run(t, 59)

	if s := r.speed(); math.Abs(s-9) > 0.5 {
		t.Errorf("settled at %.2f m/s, wish speed is 9", s)
	}
}
