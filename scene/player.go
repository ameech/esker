package scene

import (
	"forge.meech.cloud/ameech/esker/geometry"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	eyeHeight = 1.71
	moveSpeed = 0.08
	mouseSensitivity = 0.002
	gravity = 0.015 // ~0.015 per tick ≈ 9.8 m/s²
	jumpImpulse = 0.20

	// stepHeight is how tall a ledge the player can walk up without jumping.
	// Quake used 18 units; at 32 units to the meter that's a bit over half a meter,
	// and Quake's stairs were built as 16-unit risers to sit comfortably under it.
	stepHeight = 0.56
)

type Player struct {
	Node
	Velocity geometry.Vec3
	Half geometry.Vec3 // AABB half-extents
	Camera *Camera
	Mouse MouseLook
	Radius float64
	Grounded bool
}

func (p *Player) Update(level *Level) {
	p.UpdateLook()

    dir := p.inputDir()          // returns direction, doesn't move
    p.handleJump()

    p.Velocity.Y -= gravity

    p.moveHorizontal(level, dir.MulScalar(moveSpeed))

    p.Grounded = false
    p.moveVertical(level, geometry.Vec3{Y: p.Velocity.Y})

    target := p.Position.Add(geometry.Vec3{Y: eyeHeight})
    p.Camera.Position = geometry.Vec3{
        X: target.X,
        Y: geometry.ScalarLerp(p.Camera.Position.Y, target.Y, 0.2),
        Z: target.Z,
    }
}

func (p *Player) moveHorizontal(level *Level, dir geometry.Vec3) {
	if dir.Length() == 0 {
		return
	}

	flat, pushed := p.slide(level, p.Position, dir)

	if !pushed || !p.Grounded {
	    p.Position = flat
	    return
	}

	raised := p.Position.Add(geometry.Vec3{Y: stepHeight})
	stepped, _ := p.slide(level, raised, dir)

	if p.horizontalDist(p.Position, stepped) > p.horizontalDist(p.Position, flat) {
	    p.Position = stepped
	    return
	}

	p.Position = flat
}

// slide applies a horizontal delta from `from` and resolves the result against
// the level, returning where the player actually ends up.
func (p *Player) slide(level *Level, from, dir geometry.Vec3) (geometry.Vec3, bool) {
	to := from
	to.X += dir.X
	to.Z += dir.Z
	to, _, pushed := level.Resolve(to, p.Radius)
	return to, pushed
}

// horizontalDist measures how far apart two positions are ignoring height, so
// that a move which gained elevation isn't credited for the climb.
func (p *Player) horizontalDist(a, b geometry.Vec3) float64 {
	d := b.Sub(a)
	d.Y = 0
	return d.Length()
}

func (p *Player) moveVertical(level *Level, delta geometry.Vec3) {
    p.Position = p.Position.Add(delta)
    pos, grounded, _ := level.Resolve(p.Position, p.Radius)
    p.Position = pos
    if grounded {
        p.Grounded = true
        p.Velocity.Y = 0
    }
}

func (p *Player) UpdateLook() {
 	dx, dy := p.Mouse.Delta()

    p.Rotation.Y -= float64(dx) * mouseSensitivity
    p.Camera.Pitch(float64(dy) * mouseSensitivity)
    p.Camera.Rotation.Y = p.Rotation.Y
}

func (p *Player) handleJump() {
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) && p.Grounded {
		p.Velocity.Y = jumpImpulse
		p.Grounded = false
	}
}

func (p *Player) inputDir() geometry.Vec3 {
	dir := geometry.Vec3{}

	// Forward
	if ebiten.IsKeyPressed(ebiten.KeyW) {
		dir = dir.Add(p.Forward())
	}

	// Backward
	if ebiten.IsKeyPressed(ebiten.KeyS) {
		dir = dir.Sub(p.Forward())
	}

	// Left
	if ebiten.IsKeyPressed(ebiten.KeyA) {
		dir = dir.Add(p.Left())
	}

	// Right
	// Should be cross product of forward and world up
	if ebiten.IsKeyPressed(ebiten.KeyD) {
		dir = dir.Sub(p.Left())
	}

	if dir.Length() > 0 {
		return dir.Normalize()
	}

	return dir
}

func (p *Player) Forward() geometry.Vec3 {
	d := geometry.RotationY(p.Rotation.Y).MulVec4(geometry.Vec3{Z: -1}.Dir())

	return d.Vec3Dir()
}

func (p *Player) Left() geometry.Vec3 {
	d := geometry.RotationY(p.Rotation.Y).MulVec4(geometry.Vec3{X: -1}.Dir())

	return d.Vec3Dir()
}
