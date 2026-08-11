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

 // p.UpdateLook()

 //    dir := p.inputDir()          // returns direction, doesn't move
    p.handleJump()

 //    if !p.Grounded {
 //        p.Velocity.Y -= gravity
 //    }

 //    p.moveHorizontal(level, dir.MulScalar(moveSpeed))
 //    p.moveVertical(level, geometry.Vec3{Y: p.Velocity.Y})

 //    p.Camera.Position = p.Position.Add(geometry.Vec3{Y: eyeHeight})

	p.Move()

	if !p.Grounded {
		p.Velocity.Y -= gravity
	}

	p.Position = p.Position.Add(p.Velocity)
	p.collide(level)

	p.Camera.Position = p.Position.Add(geometry.Vec3{Y: eyeHeight})
}

func (p *Player) collide(level *Level) {
	p.Position, p.Grounded = level.Resolve(p.Position, p.Radius)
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

func (p *Player) Move() {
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
    	p.Position = p.Position.Add(dir.Normalize().MulScalar(moveSpeed))
	}
}

func (p *Player) Forward() geometry.Vec3 {
	d := geometry.RotationY(p.Rotation.Y).MulVec4(geometry.Vec3{Z: -1}.Dir())

	return d.Vec3Dir()
}

func (p *Player) Left() geometry.Vec3 {
	d := geometry.RotationY(p.Rotation.Y).MulVec4(geometry.Vec3{X: -1}.Dir())

	return d.Vec3Dir()
}
