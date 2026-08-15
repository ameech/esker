package game

import (
	"math"
	"strconv"
	"testing"
	"time"

	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/esk"
)

// A nil level means no collision geometry, so an entity falls freely and
// horizontal intent is never blocked. That isolates the seam under test: does a
// script's decision actually reach the entity table?
func newTestHost(t *testing.T, src string) (esk.Kernel, *Host) {
	t.Helper()

	k := esk.NewKernel()
	h := NewHost(k, nil)
	h.InstallBuiltins()

	if _, err := k.Boot(src); err != nil {
		t.Fatalf("boot: %v", err)
	}
	return k, h
}

func run(t *testing.T, k esk.Kernel, h *Host, frames int) {
	t.Helper()

	const dt = 1.0 / 60.0
	for i := range frames {
		effects, err := k.Tick(&esk.Facts{DT: dt, Frame: uint64(i)})
		if err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
		h.ApplyEffects(effects, dt)
	}
}

func TestScriptSpawnAndMoveReachTheEntityTable(t *testing.T) {
	k, h := newTestHost(t, `
		(spawn-tagged 'grunt "grunt" 0 10 0)
		(define (walk dt) (move-and-slide (find-tagged 'grunt) 1 0 0))
		(on-tick 'walk)
	`)

	run(t, k, h, 60) // one second

	ent := h.resolve(h.tags["grunt"])
	if ent == nil {
		t.Fatal("grunt is not in the entity table")
	}
	if ent.kind != "grunt" {
		t.Errorf("kind = %q, want %q", ent.kind, "grunt")
	}

	// One second of 1 m/s intent, but this grunt spawned at y=10 with no floor
	// under it, so it is falling the whole time and air control caps how much
	// of that wish speed applies. Expect most of a meter, not exactly one —
	// under the old position-based movement this read exactly 1.0.
	if ent.x < 0.7 || ent.x > 1.0 {
		t.Errorf("x = %g, want a bit under 1 (air-capped at %g m/s)",
			ent.x, scene.DefaultMoveParams().AirWishSpeedCap)
	}
	// Gravity is integrated by the host, not the script: ~½gt² below the spawn.
	if ent.y > 10-4 {
		t.Errorf("y = %g, want it to have fallen well below 10", ent.y)
	}
}

// loop runs the tick loop on its own goroutine, the way the game does, so that
// Run has something to land in — Run blocks until a Tick picks its form up, so
// calling it with no loop turning is a deadlock by construction.
//
// The returned stop function joins the loop, so the caller can inspect host
// state afterwards without racing it.
func loop(t *testing.T, k esk.Kernel, h *Host) (stop func()) {
	t.Helper()

	done := make(chan struct{})
	stopped := make(chan struct{})

	go func() {
		defer close(stopped)
		const dt = 1.0 / 60.0
		for {
			select {
			case <-done:
				return
			default:
			}
			effects, err := k.Tick(&esk.Facts{DT: dt})
			if err != nil {
				t.Errorf("tick: %v", err)
				return
			}
			h.ApplyEffects(effects, dt)
			time.Sleep(time.Millisecond)
		}
	}()

	return func() {
		close(done)
		<-stopped
	}
}

func TestDespawnInvalidatesTheHandle(t *testing.T) {
	k, h := newTestHost(t, `(define e (spawn "crate" 0 0 0))`)

	// spawn reserves its slot synchronously at Boot, so the handle exists before
	// any tick applies the effect. Read it before the loop starts, to keep every
	// read of h on this goroutine.
	if len(h.entities) != 1 {
		t.Fatalf("want 1 entity, got %d", len(h.entities))
	}
	live := h.entities[0].handle

	stop := loop(t, k, h)
	if _, err := k.Run(`(despawn e)`); err != nil {
		t.Fatalf("despawn: %v", err)
	}
	// The slot is reused, and the stale handle must not alias the new occupant.
	if _, err := k.Run(`(spawn "barrel" 5 0 5)`); err != nil {
		t.Fatalf("respawn: %v", err)
	}
	stop()

	run(t, k, h, 2) // flush what the last Run queued but didn't get applied

	if h.resolve(live) != nil {
		t.Error("a stale handle aliases the entity that reused its slot")
	}
	if got := h.entities[0].kind; got != "barrel" {
		t.Errorf("slot 0 kind = %q, want %q", got, "barrel")
	}
}

// face-toward then "walk forward" is the whole movement vocabulary the AI has,
// so if the yaw convention disagrees with RotationY by so much as a sign, every
// monster in the game walks somewhere other than at you. Distance closing is the
// only assertion that actually pins that down.
func TestFaceTowardThenWalkClosesTheDistance(t *testing.T) {
	// Targets on each axis and diagonally, since a sign error shows up on one
	// axis at a time.
	targets := []struct {
		name string
		x, z float64
	}{
		{"+x", 10, 0},
		{"-x", -10, 0},
		{"+z", 0, 10},
		{"-z", 0, -10},
		{"diagonal", 7, 7},
		{"diagonal behind", -7, -7},
	}

	for _, tc := range targets {
		t.Run(tc.name, func(t *testing.T) {
			k, h := newTestHost(t, `
				(define hunter (spawn "hunter" 0 0 0))
				(define prey (spawn "prey" `+fmtFloat(tc.x)+` 0 `+fmtFloat(tc.z)+`))
				(define (hunt dt)
				  (begin
				    (face-toward hunter prey)
				    (move-and-slide hunter 0 0 -4)))
				(on-tick 'hunt)
			`)

			hunter := h.entities[0]
			prey := h.entities[1]

			// One frame first: spawn reserves the slot immediately but the
			// POSITION only lands when the effect applies, so measuring before
			// this would compare two entities still sitting at the origin.
			run(t, k, h, 1)

			before := dist2D(hunter, prey)
			if before == 0 {
				t.Fatal("the two entities are on top of each other; the test proves nothing")
			}

			run(t, k, h, 30) // half a second
			after := dist2D(hunter, prey)

			if after >= before {
				t.Errorf("distance went %0.2f → %0.2f; the hunter is walking away from its target",
					before, after)
			}
		})
	}
}

func dist2D(a, b *hostEntity) float64 {
	dx, dz := b.x-a.x, b.z-a.z
	return math.Sqrt(dx*dx + dz*dz)
}

func fmtFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func TestDebugLinesDoNotAccumulateAcrossFrames(t *testing.T) {
	k, h := newTestHost(t, `
		(define (draw dt) (draw-line 0 0 0 1 1 1))
		(on-tick 'draw)
	`)

	run(t, k, h, 10)

	if len(h.DebugLines) != 1 {
		t.Errorf("DebugLines = %d after 10 frames, want 1 — they are accumulating",
			len(h.DebugLines))
	}
}
