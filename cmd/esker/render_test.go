package main

import (
	"math"
	"path/filepath"
	"testing"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/render"
	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/esk"
	"forge.meech.cloud/ameech/esker/game"
	"forge.meech.cloud/ameech/esker/gamedir"
)

// The framebuffer is a byte slice and the projection is arithmetic, so the whole
// render path runs without a window. Only RunGame needs a display.
func newTestGame(t *testing.T, script string) *Game {
	t.Helper()

	fb := render.NewFramebuffer(128, 128)
	k := esk.NewKernel()
	h := game.NewHost(k, nil)
	h.InstallBuiltins()

	if _, err := k.Boot(script); err != nil {
		t.Fatalf("boot: %v", err)
	}

	g := &Game{
		Framebuffer:  fb,
		Viewport:     render.NewViewport(fb, 1),
		ShowEntities: true,
		Kernel:       k,
		Host:         h,
		Player: scene.Player{
			Camera: &scene.Camera{Perspective: 1.73},
		},
	}

	// One frame, so the spawn effect is applied.
	const dt = 1.0 / 60.0
	effects, err := k.Tick(&esk.Facts{DT: dt})
	if err != nil {
		t.Fatalf("tick: %v", err)
	}
	h.ApplyEffects(effects, dt)

	return g
}

func (g *Game) testViewMatrix() geometry.Mat4 {
	return geometry.
		Perspective(g.Player.Camera.Perspective).
		MulMat4(g.Player.Camera.ViewMatrix())
}

func pixelsDrawn(f *render.Framebuffer) int {
	n := 0
	for i := 3; i < len(f.Pixels); i += 4 {
		if f.Pixels[i] != 0 {
			n++
		}
	}
	return n
}

// The demo's entities have no models. Before the debug pass they were simulated
// and completely invisible, which is the thing this proves is fixed.
func TestEntitiesAreVisible(t *testing.T) {
	g := newTestGame(t, `(spawn "grunt" 0 0 -5)`)

	g.Framebuffer.Clear()
	g.renderDebug(g.testViewMatrix())

	if pixelsDrawn(g.Framebuffer) == 0 {
		t.Error("an entity five meters ahead drew nothing")
	}
}

func TestShowEntitiesTurnsTheDebugViewOff(t *testing.T) {
	g := newTestGame(t, `(spawn "grunt" 0 0 -5)`)
	g.ShowEntities = false

	g.Framebuffer.Clear()
	g.renderDebug(g.testViewMatrix())

	if n := pixelsDrawn(g.Framebuffer); n != 0 {
		t.Errorf("show-entities is off but %d pixels were drawn", n)
	}
}

func TestScriptDrawLinesAreRendered(t *testing.T) {
	g := newTestGame(t, `
		(define (draw dt) (draw-line -1 0 -5 1 0 -5))
		(on-tick 'draw)
	`)
	g.ShowEntities = false // isolate the draw-line path

	const dt = 1.0 / 60.0
	effects, err := g.Kernel.Tick(&esk.Facts{DT: dt})
	if err != nil {
		t.Fatal(err)
	}
	g.Host.ApplyEffects(effects, dt)

	g.Framebuffer.Clear()
	g.renderDebug(g.testViewMatrix())

	if pixelsDrawn(g.Framebuffer) == 0 {
		t.Error("(draw-line ...) produced no pixels")
	}
}

// You are the player entity now, so its box would be drawn around your own eye
// — a wireframe cage across the whole view, every frame.
func TestThePlayersOwnBoxIsNotDrawn(t *testing.T) {
	g := newTestGame(t, `(spawn "player" 0 0 -5)`)

	g.Framebuffer.Clear()
	g.renderDebug(g.testViewMatrix())

	if n := pixelsDrawn(g.Framebuffer); n != 0 {
		t.Errorf("the player's own debug box drew %d pixels", n)
	}
}

// An entity behind the camera must not project onto the screen — the classic
// negative-W mirror bug.
func TestEntityBehindTheCameraIsNotDrawn(t *testing.T) {
	g := newTestGame(t, `(spawn "grunt" 0 0 5)`)

	g.Framebuffer.Clear()
	g.renderDebug(g.testViewMatrix())

	if n := pixelsDrawn(g.Framebuffer); n != 0 {
		t.Errorf("an entity behind the camera drew %d pixels", n)
	}
}

// The simulation is only half the frame. This measures the other half against
// the real level, at the real framebuffer size.
func BenchmarkRenderLevel(b *testing.B) {
	dir, err := gamedir.Open(filepath.Join("..", "..", gamedir.Default))
	if err != nil {
		b.Fatal(err)
	}

	k := esk.NewKernel()
	h := game.NewHost(k, dir)
	h.InstallBuiltins()
	if _, err := k.Boot(`(load-map "jrbase1.map")`); err != nil {
		b.Fatal(err)
	}

	const dt = 1.0 / 60.0
	effects, err := k.Tick(&esk.Facts{DT: dt})
	if err != nil {
		b.Fatal(err)
	}
	h.ApplyEffects(effects, dt)

	fb := render.NewFramebuffer(renderWidth, renderHeight)
	g := &Game{
		Framebuffer: fb,
		Viewport:    render.NewViewport(fb, 1),
		Kernel:      k,
		Host:        h,
		Player: scene.Player{
			Camera: &scene.Camera{Perspective: 1.73},
		},
	}
	g.Player.Teleport(h.Level().PlayerStart)

	g.render()
	b.Logf("nodes: %d (%d drawn after culling), lights: %d, %dx%d",
		len(h.Level().Nodes), g.drawn, len(h.Level().Lights), renderWidth, renderHeight)

	b.ResetTimer()
	for b.Loop() {
		g.render()
	}
}

// Culling has to actually reject things, and the amount it rejects depends
// entirely on where you look: down the length of a level almost everything is
// genuinely in view, while facing a wall almost nothing is.
func TestCullingRejectsWhatIsBehindYou(t *testing.T) {
	dir, err := gamedir.Open(filepath.Join("..", "..", gamedir.Default))
	if err != nil {
		t.Fatal(err)
	}

	k := esk.NewKernel()
	h := game.NewHost(k, dir)
	h.InstallBuiltins()
	if _, err := k.Boot(`(load-map "jrbase1.map")`); err != nil {
		t.Fatal(err)
	}
	const dt = 1.0 / 60.0
	effects, err := k.Tick(&esk.Facts{DT: dt})
	if err != nil {
		t.Fatal(err)
	}
	h.ApplyEffects(effects, dt)

	fb := render.NewFramebuffer(renderWidth, renderHeight)
	g := &Game{
		Framebuffer: fb,
		Viewport:    render.NewViewport(fb, 1),
		Kernel:      k,
		Host:        h,
		Player:      scene.Player{Camera: &scene.Camera{Perspective: 1.73}},
	}
	g.Player.Teleport(h.Level().PlayerStart)

	total := len(h.Level().Nodes)
	if total < 100 {
		t.Fatalf("only %d nodes; the map did not load", total)
	}

	// Looking down the level's long axis: most of it really is in front of you.
	g.render()
	forward := g.drawn

	// Turned around: the level is behind the camera.
	g.Player.Rotation.Y = math.Pi
	g.Player.Camera.Rotation.Y = math.Pi
	g.render()
	behind := g.drawn

	if behind >= forward/10 {
		t.Errorf("facing away drew %d of %d nodes (facing toward drew %d); culling is not working",
			behind, total, forward)
	}
	if forward == 0 {
		t.Error("facing the level drew nothing; culling is rejecting visible geometry")
	}
}

// Per-node light lists are an optimisation, not a lighting change: the per-face
// loop still rejects on distance, so assigning lights up front must produce a
// byte-identical frame. This renders the level both ways and compares.
func TestPerNodeLightsRenderIdentically(t *testing.T) {
	dir, err := gamedir.Open(filepath.Join("..", "..", gamedir.Default))
	if err != nil {
		t.Fatal(err)
	}

	load := func() (*Game, *scene.Level) {
		k := esk.NewKernel()
		h := game.NewHost(k, dir)
		h.InstallBuiltins()
		if _, err := k.Boot(`(load-map "jrbase1.map")`); err != nil {
			t.Fatal(err)
		}
		const dt = 1.0 / 60.0
		effects, err := k.Tick(&esk.Facts{DT: dt})
		if err != nil {
			t.Fatal(err)
		}
		h.ApplyEffects(effects, dt)

		fb := render.NewFramebuffer(renderWidth, renderHeight)
		g := &Game{
			Framebuffer: fb,
			Viewport:    render.NewViewport(fb, 1),
			Kernel:      k,
			Host:        h,
			Player:      scene.Player{Camera: &scene.Camera{Perspective: 1.73}},
		}
		g.Player.Teleport(h.Level().PlayerStart)
		return g, h.Level()
	}

	// Culled: whatever AssignLights decided at load.
	culled, _ := load()
	culled.render()
	want := append([]byte(nil), culled.Framebuffer.Pixels...)

	// Unck: every node gets the full light list, as it was before.
	full, level := load()
	for i := range level.Nodes {
		level.Nodes[i].Lights = level.Lights
	}
	full.render()

	assigned, total := 0, 0
	for i := range level.Nodes {
		total++
		assigned += len(culled.Level().Nodes[i].Lights)
	}
	t.Logf("average lights per node: %.1f of %d", float64(assigned)/float64(total), len(level.Lights))

	diff := 0
	for i := range want {
		if want[i] != full.Framebuffer.Pixels[i] {
			diff++
		}
	}
	if diff != 0 {
		t.Errorf("%d bytes differ between culled and full light lists; culling changed the image", diff)
	}
}

// Entities used to be visible only as wireframe debug boxes. They have models
// now, drawn through the normal lit path, so they must show up in an ordinary
// frame with the debug overlay off.
func TestEntitiesAreDrawnWithoutTheDebugOverlay(t *testing.T) {
	g := newTestGame(t, `(spawn "grunt" 0 0 -5)`)
	g.ShowEntities = false
	g.Ambient = 1.0

	g.Framebuffer.Clear()
	g.renderEntities(g.testViewMatrix(), render.NewFrustum(g.Viewport, nearPlane))

	if pixelsDrawn(g.Framebuffer) == 0 {
		t.Error("a grunt five meters ahead drew nothing")
	}
}

func TestPlayerModelIsNotDrawnOverTheCamera(t *testing.T) {
	g := newTestGame(t, `(spawn "player" 0 0 -5)`)
	g.ShowEntities = false
	g.Ambient = 1.0

	g.Framebuffer.Clear()
	g.renderEntities(g.testViewMatrix(), render.NewFrustum(g.Viewport, nearPlane))

	if n := pixelsDrawn(g.Framebuffer); n != 0 {
		t.Errorf("the player's own model drew %d pixels; you are inside it", n)
	}
}

func TestEntityBehindTheCameraIsNotDrawnAsAModel(t *testing.T) {
	g := newTestGame(t, `(spawn "grunt" 0 0 5)`)
	g.ShowEntities = false
	g.Ambient = 1.0

	g.Framebuffer.Clear()
	g.renderEntities(g.testViewMatrix(), render.NewFrustum(g.Viewport, nearPlane))

	if n := pixelsDrawn(g.Framebuffer); n != 0 {
		t.Errorf("a grunt behind the camera drew %d pixels", n)
	}
}
