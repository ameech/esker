package main

import (
	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/esk"
	"github.com/hajimehoshi/ebiten/v2"
)

// This file is the ONLY place in the program that knows what a keycode is.
// Everything downstream — the scene, the scripting kernel — receives intent.
// Rebinding a key means editing here and nothing else.

// mouseLook turns absolute cursor positions into per-frame deltas.
type mouseLook struct {
	lastX, lastY int
	initialized  bool
}

func (m *mouseLook) Delta() (int, int) {
	x, y := ebiten.CursorPosition()
	if !m.initialized {
		m.lastX, m.lastY = x, y
		m.initialized = true
	}
	dx, dy := x-m.lastX, y-m.lastY
	m.lastX, m.lastY = x, y
	return dx, dy
}

// readInput samples the keyboard and mouse once per frame. Both consumers are
// fed from this one sample: reading the device twice risks them disagreeing
// within a frame, which is exactly the bug that made scripts and the player
// behave differently.
func (g *Game) readInput() (esk.InputState, scene.Input) {
	var in esk.InputState

	if ebiten.IsKeyPressed(ebiten.KeyW) {
		in.Forward += 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyS) {
		in.Forward -= 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyD) {
		in.Strafe += 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyA) {
		in.Strafe -= 1
	}

	in.Jump = ebiten.IsKeyPressed(ebiten.KeySpace)
	in.Crouch = ebiten.IsKeyPressed(ebiten.KeyControl)
	in.Attack = ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	in.Use = ebiten.IsKeyPressed(ebiten.KeyE)

	// Yaw and Pitch are filled in by Update after the look is applied, so that
	// the script sees this frame's facing rather than last frame's.
	dx, dy := g.mouse.Delta()

	return in, scene.Input{
		Forward: in.Forward,
		Strafe:  in.Strafe,
		Jump:    in.Jump,
		LookX:   float64(dx),
		LookY:   float64(dy),
	}
}
