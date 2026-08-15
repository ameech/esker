package game

import (
	"math"
	"testing"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/esk"
)

// The player used to be moved by Go, integrating in per-tick units: gravity
// 0.015 and a jump impulse of 0.20 added straight to the position every frame.
// It is a script entity now, integrated here in per-second units (54 m/s² and
// 12 m/s) scaled by dt — the same motion at 60 TPS, and no longer silently
// wrong at any other rate.
//
// This test moved packages when the movement did. It is the same assertion it
// always was: if someone retunes these constants they should see this fail and
// decide deliberately, rather than discovering it by feel.
func TestJumpArcMatchesTheOldPerTickConstants(t *testing.T) {
	const (
		dt     = 1.0 / 60.0
		frames = 45

		oldGravity = 0.015 // per tick
		oldJump    = 0.20  // per tick
	)

	// No colliders, so Resolve is a no-op and this isolates the integration.
	k, h := newTestHost(t, `
		(define p (spawn "player" 0 0 0))
		(define jumped #f)
		(define (act dt)
		  (begin
		    (if jumped
		        nil
		        (begin (set-velocity-y p 12) (set! jumped #t)))
		    (move-and-slide p 0 0 0)))
		(on-tick 'act)
	`)

	ent := h.entities[0]

	var refY, refVY float64
	jumped := false

	for i := range frames {
		run(t, k, h, 1)

		// Reference: the old per-tick integration, same order of operations.
		if !jumped {
			refVY = oldJump
			jumped = true
		}
		refVY -= oldGravity
		refY += refVY

		if math.Abs(ent.y-refY) > 1e-9 {
			t.Fatalf("frame %d: y = %.12f, the old integration gives %.12f", i, ent.y, refY)
		}
	}

	if refY >= 0 {
		t.Fatalf("the reference never came back down (y = %g); the test proves nothing", refY)
	}
}

// blockZ builds a box of the given height spanning z from minZ to maxZ, sitting
// on the floor. Getting the plane senses backwards here is easy and quiet: the
// mover ends up standing on top of the obstacle it was supposed to walk into,
// and the test passes for the wrong reason.
func blockZ(height, minZ, maxZ float64) scene.Collider {
	return scene.Collider{Planes: []scene.Plane{
		{Normal: geometry.Vec3{X: 1}, D: 10},
		{Normal: geometry.Vec3{X: -1}, D: 10},
		{Normal: geometry.Vec3{Y: 1}, D: height},
		{Normal: geometry.Vec3{Y: -1}, D: 0},
		{Normal: geometry.Vec3{Z: 1}, D: maxZ},
		{Normal: geometry.Vec3{Z: -1}, D: -minZ},
	}}
}

// floor spans the test area at y <= 0, so a mover stands on something. Step-up
// only applies to a grounded mover — you cannot climb a stair in mid-air — so
// without a floor these tests would silently prove nothing.
func floor() scene.Collider {
	return scene.Collider{Planes: []scene.Plane{
		{Normal: geometry.Vec3{X: 1}, D: 20},
		{Normal: geometry.Vec3{X: -1}, D: 20},
		{Normal: geometry.Vec3{Y: 1}, D: 0},
		{Normal: geometry.Vec3{Y: -1}, D: 1},
		{Normal: geometry.Vec3{Z: 1}, D: 20},
		{Normal: geometry.Vec3{Z: -1}, D: 20},
	}}
}

// Step-up is what lets anything walk up stairs, and it moved out of Player into
// the shared solve when the player became a script entity. A mover that can't
// step is a mover stuck on the first riser.
func TestEntityWalksUpAStep(t *testing.T) {
	// A step half a meter tall — inside StepHeight — occupying everything from
	// z = -2 onward, which is ahead of a walker moving toward -Z.
	step := blockZ(0.5, -10, -2)

	k, h := newTestHost(t, `
		(define e (spawn "walker" 0 0.5 0))
		(define (walk dt) (move-and-slide e 0 0 -3))
		(on-tick 'walk)
	`)
	h.level.Colliders = []scene.Collider{floor(), step}

	ent := h.entities[0]
	ent.grounded = true

	run(t, k, h, 60)

	// Standing ON the step means the center sits a radius above its 0.5 m top.
	// Asserting y >= 0.4 would pass without climbing anything at all, since the
	// walker starts at 0.5 — the assertion has to be above where it began.
	if ent.y < 0.9 {
		t.Errorf("y = %.2f: the walker did not climb onto the 0.5 m step", ent.y)
	}
	// And it has to keep going once up there, not stall on the lip.
	if ent.z > -2.5 {
		t.Errorf("z = %.2f: the walker did not get onto the step", ent.z)
	}
}

// A wall taller than StepHeight has to stop a mover, or step-up becomes a
// wall-climbing exploit.
func TestEntityCannotStepOverAWall(t *testing.T) {
	wall := blockZ(5, -10, -2)

	k, h := newTestHost(t, `
		(define e (spawn "walker" 0 0.5 0))
		(define (walk dt) (move-and-slide e 0 0 -3))
		(on-tick 'walk)
	`)
	h.level.Colliders = []scene.Collider{floor(), wall}

	ent := h.entities[0]
	ent.grounded = true

	run(t, k, h, 60)

	if ent.y > 1 {
		t.Errorf("y = %.2f: the walker climbed a five-meter wall", ent.y)
	}
}

// The whole point of the merge: the player entity responds to input the same
// way any other entity responds to its AI, through one movement path.
func TestPlayerEntityMovesFromInput(t *testing.T) {
	k, h := newTestHost(t, `
		(define p (spawn-tagged 'player "player" 0 0.6 0))
		(define (act dt)
		  (begin
		    (set-yaw p (input-yaw))
		    (move-and-slide p 0 0 (- 0 (* (input-forward) 5)))))
		(on-tick 'act)
	`)
	// On a floor, so this measures ground movement. Airborne, air control would
	// cap it to a crawl — correctly, but that is a different test.
	h.level.Colliders = []scene.Collider{floor()}

	const dt = 1.0 / 60.0
	for i := range 60 {
		// Holding forward, facing default yaw 0 — which is -Z.
		effects, err := k.Tick(&esk.Facts{
			DT:    dt,
			Frame: uint64(i),
			Input: esk.InputState{Forward: 1},
		})
		if err != nil {
			t.Fatal(err)
		}
		h.ApplyEffects(effects, dt)
	}

	player, ok := h.Tagged("player")
	if !ok {
		t.Fatal("the player entity is not findable by tag")
	}
	if player.Position.Z > -4 {
		t.Errorf("z = %.2f after a second at 5 m/s; the player did not move forward",
			player.Position.Z)
	}
}
