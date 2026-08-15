package scene

import (
	"math"

	"forge.meech.cloud/ameech/esker/engine/geometry"
)

// The movement solve, shared by everything that moves through the level. It
// lives here rather than on Player because the player is not special: a monster
// walking up the same stairs has to do the same thing, and two copies of this
// would drift apart the first time either was tuned.

// Movement is VELOCITY based, which is the whole reason a jump doesn't kill your
// run. A mover carries horizontal velocity between frames; the intent a script
// emits is a wish direction and a speed to accelerate TOWARD, not a distance to
// cover. Position-based movement — where each frame's displacement is computed
// from scratch — has no momentum to carry, so leaving the ground drops you to
// whatever the air number happens to be.
//
// MoveParams are the feel knobs. They live on the Level so they can be tuned
// from the REPL while you walk around — this is the kind of number nobody gets
// right by reasoning, only by playing.
//
// Defaults are Quake's, converted from its 32-units-to-the-meter scale.
type MoveParams struct {
	// Friction is how hard the ground slows you, per second. Air has none:
	// Quake applies friction only when you're standing on something.
	Friction float64

	// StopSpeed keeps friction from taking forever to bring a slow mover to
	// rest — below it, friction is applied as though you were going this fast.
	// Quake's 100 units/s.
	StopSpeed float64

	// GroundAccel is how fast you reach your wish speed with your feet down.
	GroundAccel float64

	// AirAccel is the same idea in the air, but AirWishSpeedCap is what makes
	// air control feel like steering rather than walking: you may only ever
	// accelerate toward a fraction of a meter per second while airborne, so
	// existing momentum dominates. Quake's 30 units/s. This one number is the
	// difference between "air control" and "flying".
	AirAccel        float64
	AirWishSpeedCap float64
}

func DefaultMoveParams() MoveParams {
	return MoveParams{
		Friction:        4.0,
		StopSpeed:       3.125,
		GroundAccel:     10.0,
		AirAccel:        10.0,
		AirWishSpeedCap: 0.9375,
	}
}

// ApplyFriction slows a grounded mover. Airborne movers are returned untouched:
// air drag would fight the momentum this whole model exists to preserve.
func ApplyFriction(v geometry.Vec3, grounded bool, dt float64, p MoveParams) geometry.Vec3 {
	if !grounded {
		return v
	}

	speed := math.Hypot(v.X, v.Z)
	if speed < 0.01 {
		v.X, v.Z = 0, 0
		return v
	}

	control := max(speed, p.StopSpeed)
	scale := max(0, speed-control*p.Friction*dt) / speed

	v.X *= scale
	v.Z *= scale
	return v
}

// Accelerate nudges velocity toward wishDir, but only up to wishSpeed ALONG that
// direction. Projecting current velocity onto the wish direction first is what
// makes this a speed limit you can steer around rather than a hard clamp — and
// it is exactly the property Quake players learned to exploit as strafe jumping.
func Accelerate(v, wishDir geometry.Vec3, wishSpeed, accel, dt float64) geometry.Vec3 {
	current := v.X*wishDir.X + v.Z*wishDir.Z
	add := wishSpeed - current
	if add <= 0 {
		return v // already going that fast in that direction
	}

	step := min(accel*wishSpeed*dt, add)
	v.X += step * wishDir.X
	v.Z += step * wishDir.Z
	return v
}

// AirAccelerate is Accelerate with the wish speed capped, so that steering in
// the air can redirect momentum but never build it.
func AirAccelerate(v, wishDir geometry.Vec3, wishSpeed, dt float64, p MoveParams) geometry.Vec3 {
	capped := min(wishSpeed, p.AirWishSpeedCap)

	current := v.X*wishDir.X + v.Z*wishDir.Z
	add := capped - current
	if add <= 0 {
		return v
	}

	// Note the full wishSpeed here, not the capped one: the cap limits the
	// speed you may reach, not how briskly you may steer toward it.
	step := min(p.AirAccel*wishSpeed*dt, add)
	v.X += step * wishDir.X
	v.Z += step * wishDir.Z
	return v
}

// StepHeight is how tall a ledge a mover can walk up without jumping. Quake used
// 18 units; at 32 units to the meter that's a bit over half a meter, and Quake's
// stairs were built as 16-unit risers to sit comfortably under it.
const StepHeight = 0.56

// Slide moves horizontally by delta and resolves the result against the level.
//
// The step-up is the whole reason this isn't one Resolve call: walking into a
// stair riser reports a collision, so the move is retried from a raised position
// and whichever attempt got further horizontally wins. Measuring horizontally is
// what stops a mover being credited for the climb itself and hopping up walls.
//
// grounded is the mover's state from the previous frame — you cannot step up
// while already in the air.
func Slide(l *Level, pos, delta geometry.Vec3, radius float64, grounded bool) geometry.Vec3 {
	if delta.X == 0 && delta.Z == 0 {
		return pos
	}

	flat, pushed := slideFrom(l, pos, delta, radius)
	if !pushed || !grounded {
		return flat
	}

	// Only step over something you can't already walk up. Resolve pushes you out
	// along the surface normal, so a ramp LIFTS you as it blocks you while a
	// stair riser — a vertical face — does not. Stepping on a ramp launches you
	// StepHeight into the air every time the slope touches you and you spend the
	// rest of the frame falling back onto it, which is what slope jitter is.
	//
	// The tempting alternative, asking whether the blocking surface was
	// walkable, does not work: Resolve reports walkability across every brush at
	// once, so the floor you are standing on marks a stair riser walkable and
	// you lose stairs entirely. Measuring horizontal progress instead fails too
	// — a shallow ramp makes LESS progress than a riser does.
	if flat.Y > pos.Y+slopeLift {
		return flat
	}

	raised := pos.Add(geometry.Vec3{Y: StepHeight})
	stepped, _ := slideFrom(l, raised, delta, radius)

	if horizontalDist(pos, stepped) > horizontalDist(pos, flat) {
		return stepped
	}
	return flat
}

// slopeLift is how much upward push counts as "this is a slope, not a step".
// A ramp of even ten degrees lifts a mover by tens of centimeters when it
// blocks it; a riser lifts it by exactly nothing.
const slopeLift = 0.01

func slideFrom(l *Level, from, delta geometry.Vec3, radius float64) (geometry.Vec3, bool) {
	to := from
	to.X += delta.X
	to.Z += delta.Z
	to, _, pushed := l.Resolve(to, radius)
	return to, pushed
}

// GroundProbe is how far below a mover to look for a floor. Quake traced one
// unit; this is roughly that at meter scale.
const GroundProbe = 0.03

// OnGround asks whether there is walkable ground beneath a mover, which is a
// different question from "did the level push me this frame".
//
// The collide-this-frame answer is momentary: walking up a slope you only
// actually penetrate the surface every few frames, so it flickers, and anything
// keyed off it — friction most of all — flickers with it. That reads as ice.
// Probing a fixed distance down is stable regardless of what happened this
// frame.
func OnGround(l *Level, pos, velocity geometry.Vec3, radius float64) bool {
	// Rising means you have left the ground under your own power, whatever is
	// still within probe distance below you. Without this a jump spends its
	// first frames "grounded" and gets ground friction applied to it.
	if velocity.Y > 0.1 {
		return false
	}

	_, walkable, _ := l.Resolve(pos.Sub(geometry.Vec3{Y: GroundProbe}), radius)
	return walkable
}

// horizontalDist ignores height, so a move that gained elevation isn't credited
// for the climb.
func horizontalDist(a, b geometry.Vec3) float64 {
	d := b.Sub(a)
	d.Y = 0
	return d.Length()
}

// Settle applies vertical motion and reports whether the mover ended up standing
// on something.
func Settle(l *Level, pos geometry.Vec3, dy, radius float64) (geometry.Vec3, bool) {
	pos.Y += dy
	out, grounded, _ := l.Resolve(pos, radius)
	return out, grounded
}
