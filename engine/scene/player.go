package scene

import "forge.meech.cloud/ameech/esker/engine/geometry"

// Player is no longer a mover. The player is an ordinary script entity — it goes
// through move-and-slide and the host's collision solve exactly like a monster
// does — so what's left here is the camera rig: where the view points, and where
// the eye sits relative to the entity it is following.
//
// Look stays in Go on purpose. Mouse sensitivity and the pitch clamp are input
// device concerns, and scripts see only the resulting yaw, via Facts.Input.

const (
	eyeHeight        = 1.71
	mouseSensitivity = 0.003

	// eyeLerp smooths the eye's vertical travel so that stepping up a stair is
	// not a snap. Per-tick, not per-second: it is a smoothing factor, not a rate.
	eyeLerp = 0.2
)

type Player struct {
	Node
	Camera *Camera
}

// UpdateLook turns this frame's mouse delta into yaw and pitch.
func (p *Player) UpdateLook(in Input) {
	p.Rotation.Y -= in.LookX * mouseSensitivity
	p.Camera.Pitch(in.LookY * mouseSensitivity)
	p.Camera.Rotation.Y = p.Rotation.Y
}

// Follow places the eye at the entity the player is driving. The horizontal
// position tracks exactly; the vertical is smoothed, which is what makes a
// step-up read as a step rather than a jolt.
func (p *Player) Follow(pos geometry.Vec3) {
	p.Position = pos

	target := pos.Add(geometry.Vec3{Y: eyeHeight})
	p.Camera.Position = geometry.Vec3{
		X: target.X,
		Y: geometry.ScalarLerp(p.Camera.Position.Y, target.Y, eyeLerp),
		Z: target.Z,
	}
}

// Teleport moves the eye without smoothing, for a spawn or a map change where
// lerping across the level would look like a fall.
func (p *Player) Teleport(pos geometry.Vec3) {
	p.Position = pos
	p.Camera.Position = pos.Add(geometry.Vec3{Y: eyeHeight})
}
