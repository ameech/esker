package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"

	_ "net/http/pprof"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/render"
	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/engine/texture"
	"forge.meech.cloud/ameech/esker/esk"
	"forge.meech.cloud/ameech/esker/game"
	"forge.meech.cloud/ameech/esker/gamedir"
	"github.com/hajimehoshi/ebiten/v2"
)

const (
	width          = 1280
	height         = 960
	ticksPerSecond = 60

	renderWidth  = 640
	renderHeight = 480
)

type Game struct {
	Framebuffer *render.Framebuffer
	Viewport    render.Viewport
	Player      scene.Player
	Kernel      esk.Kernel
	Host        *game.Host

	// Pulled out of the render call so they can be tuned live.
	Ambient float64

	// ShowEntities overlays each entity's collision box and facing as wireframe.
	// Off by default now that entities have models — it is a debug view of the
	// collision shape, not the way to see them.
	ShowEntities bool

	mouse mouseLook

	// drawn counts the nodes that survived culling last frame.
	drawn int

	// visible is the per-frame draw list, reused so that sorting doesn't
	// allocate 1178 entries every frame.
	visible []nodeOrder

	// entityMeshes caches the generated model per entity kind; entityLights is
	// scratch for the lights reaching the entity being drawn.
	entityMeshes map[string]*scene.Mesh
	entityLights []scene.Light

	// Audio is nil in tests and any headless run, which makes the game silent
	// rather than broken.
	Audio *audioSystem
	frame uint64

	// seenMap tracks which map the player was last placed in, so that loading a
	// new one from a script moves them to its spawn point.
	seenMap uint64
}

// nodeOrder is one entry in the draw list: which node, and how far from the eye.
// Sorting these rather than the nodes themselves keeps a 128-byte matrix out of
// the swap.
type nodeOrder struct {
	index int
	dist2 float64
}

// Level is the host's, not the Game's. One owner, and the pointer stays valid
// across map loads because the host overwrites the level in place.
func (g *Game) Level() *scene.Level { return g.Host.Level() }

func (g *Game) Update() error {
	g.frame++

	// 1. TICK FIRST.
	//
	// Tick drains queued REPL forms and runs script handlers. Anything decided
	// this frame — a retune, a redefinition, an effect — must land before the
	// simulation that reads it. Running Player.Update first would make every
	// change apply a frame late.
	//
	// Ebitengine calls Update at a fixed TPS, so dt is a constant rather than
	// measured wall clock. No spikes to clamp.
	dt := 1.0 / float64(ebiten.TPS())

	// One device sample per frame, handed to both consumers.
	scriptInput, playerInput := g.readInput()

	// Look BEFORE the tick. The player's movement intent is relative to where it
	// is facing, and the script reads that facing out of Facts.Input — so the
	// yaw handed to the script has to be this frame's, not last frame's, or
	// turning and walking at the same time drifts.
	g.Player.UpdateLook(playerInput)
	scriptInput.Yaw = g.Player.Rotation.Y
	scriptInput.Pitch = g.Player.Camera.Rotation.X

	effects, err := g.Kernel.Tick(&esk.Facts{
		DT:    dt,
		Frame: g.frame,
		Input: scriptInput,
	})
	if err != nil {
		fmt.Println("tick error:", err)
	}

	// 2. Apply effects — the only place engine state changes, and now that
	//    includes the player. Movement, gravity, collision and step-up all
	//    happen inside here, for every entity alike.
	g.Host.ApplyEffects(effects, dt)

	// 3. Drain the sounds the frame decided on. Same discipline as everything
	//    else: scripts named a clip, they did not make a noise.
	for _, clip := range g.Host.Sounds() {
		g.Audio.Play(clip)
	}

	// 4. A script may have just loaded a map out from under the player.
	g.followMapChange()

	// 5. Put the eye where the player entity ended up. Go no longer moves
	//    anything — it follows.
	if player, ok := g.Host.Tagged("player"); ok {
		g.Player.Follow(player.Position)
	}

	// 6. Render.
	g.render()

	return nil
}

// followMapChange snaps the eye to the new map's spawn point rather than
// smoothing to it — lerping the camera across a level looks like falling.
//
// The player ENTITY isn't moved here: it belongs to the scripts, and the demo's
// scene builder spawns it at (player-start) on the first frame that has a map.
// A game whose scripts don't do that gets a camera at the spawn and no body,
// which is the honest result rather than Go quietly inventing one.
func (g *Game) followMapChange() {
	gen := g.Host.MapGeneration()
	if gen == g.seenMap {
		return
	}
	g.seenMap = gen

	g.Player.Teleport(g.Level().PlayerStart)
}

// nearPlane is where the view frustum starts, in meters. Shared by the triangle
// path and the debug lines so they clip identically.
const nearPlane = 0.1

// viewProjection is the camera's combined projection and view matrix.
func (g *Game) viewProjection() geometry.Mat4 {
	return geometry.
		Perspective(g.Player.Camera.Perspective).
		MulMat4(g.Player.Camera.ViewMatrix())
}

func (g *Game) render() {
	g.Framebuffer.Clear()

	level := g.Level()
	vp := g.viewProjection()

	// Frustum culling. Most of a level is behind you or off to the side, and
	// without this every brush of it is transformed and rasterized anyway.
	frustum := render.NewFrustum(g.Viewport, nearPlane)
	eye := g.Player.Camera.Position

	g.visible = g.visible[:0]
	for i := range level.Nodes {
		n := &level.Nodes[i]
		if n.HasBounds && !frustum.BoxVisible(vp.MulMat4(n.ModelMatrix()), n.Min, n.Max) {
			continue
		}
		center := n.Min.Add(n.Max).MulScalar(0.5)
		d := center.Sub(eye)
		g.visible = append(g.visible, nodeOrder{index: i, dist2: d.Dot(d)})
	}

	// Front to back. The rasterizer depth-tests BEFORE it samples a texture, so
	// drawing the nearest geometry first means everything hidden behind it fails
	// that test and costs a barycentric interpolation rather than a texture
	// fetch and a write. Back to front would paint every layer in full.
	sort.Slice(g.visible, func(a, b int) bool {
		return g.visible[a].dist2 < g.visible[b].dist2
	})

	g.drawn = len(g.visible)
	for _, v := range g.visible {
		n := &level.Nodes[v.index]
		model := n.ModelMatrix()

		render.RenderMesh(
			g.Framebuffer,
			g.Viewport,
			n.Mesh,
			model,
			vp.MulMat4(model),
			n.Lights,
			nearPlane,
			g.Ambient,
		)
	}

	g.renderEntities(vp, frustum)
	g.renderDebug(vp)
}

// entityHeight is how tall an entity stands. Entities carry a collision radius
// but no height of their own yet.
const entityHeight = 1.8

// entityMesh returns the model for a kind, building it on first use. Nobody has
// modelled these yet, so they are generated: a crude figure, sized from the
// entity's own collision radius, in a colour that tells the kinds apart.
func (g *Game) entityMesh(kind string, radius float64) *scene.Mesh {
	if m, ok := g.entityMeshes[kind]; ok {
		return m
	}
	if g.entityMeshes == nil {
		g.entityMeshes = map[string]*scene.Mesh{}
	}

	var tex *texture.Texture
	switch kind {
	case "player":
		tex = texture.Solid(90, 220, 90)
	case "grunt":
		tex = texture.Solid(150, 140, 120)
	default:
		tex = texture.Solid(180, 90, 90)
	}

	m := scene.FigureMesh(radius, entityHeight, tex)
	g.entityMeshes[kind] = m
	return m
}

// renderEntities draws the things the scripts spawned. Unlike the wireframe
// debug boxes these go through the normal lit, textured, depth-tested path, so
// a monster behind a wall is behind the wall.
func (g *Game) renderEntities(vp geometry.Mat4, frustum render.Frustum) {
	level := g.Level()

	for _, e := range g.Host.EntityViews() {
		// You are inside your own model.
		if e.Kind == "player" {
			continue
		}

		// The entity's position is the centre of its collision sphere; the mesh
		// stands on its feet.
		feet := e.Position.Sub(geometry.Vec3{Y: e.Radius})
		model := geometry.Translate(feet).MulMat4(geometry.RotationY(e.Yaw))
		mvp := vp.MulMat4(model)

		lo := feet.Sub(geometry.Vec3{X: e.Radius, Z: e.Radius})
		hi := feet.Add(geometry.Vec3{X: e.Radius, Y: entityHeight, Z: e.Radius})
		if !frustum.BoxVisible(vp, lo, hi) {
			continue
		}

		g.entityLights = level.LightsNear(lo, hi, g.entityLights)

		render.RenderMesh(
			g.Framebuffer,
			g.Viewport,
			g.entityMesh(e.Kind, e.Radius),
			model,
			mvp,
			g.entityLights,
			nearPlane,
			g.Ambient,
		)
	}
}

// renderDebug draws what has no surface yet: script draw-line output and the
// entities themselves. Entities are simulated but have no models, so without
// this the demo's grunts chase the player entirely invisibly.
//
// Drawn after the world and without depth testing, so debug geometry shows
// through walls — which is what you want from a debug view.
func (g *Game) renderDebug(vp geometry.Mat4) {
	for _, l := range g.Host.DebugLines {
		render.DrawWorldLine(g.Framebuffer, g.Viewport, vp,
			geometry.Vec3{X: l.X1, Y: l.Y1, Z: l.Z1},
			geometry.Vec3{X: l.X2, Y: l.Y2, Z: l.Z2},
			nearPlane, 255, 64, 64)
	}

	if !g.ShowEntities {
		return
	}

	for _, e := range g.Host.EntityViews() {
		// Skip the one you are standing inside. Now that the player is an
		// ordinary entity it gets a box like everything else, and from inside it
		// that box is just a wireframe cage across the whole view.
		if e.Kind == "player" {
			continue
		}

		// A box as tall as a person, as wide as the entity's collision radius.
		half := geometry.Vec3{X: e.Radius, Y: entityHeight / 2, Z: e.Radius}
		center := e.Position.Add(geometry.Vec3{Y: entityHeight / 2})

		r, gr, b := entityColor(e)
		render.DrawWorldBox(g.Framebuffer, g.Viewport, vp, center, half, nearPlane, r, gr, b)

		// A stub pointing where the entity faces, so you can see face-toward
		// working rather than inferring it from movement.
		facing := geometry.RotationY(e.Yaw).
			MulVec4(geometry.Vec3{Z: -1}.Dir()).
			Vec3Dir()
		render.DrawWorldLine(g.Framebuffer, g.Viewport, vp,
			center, center.Add(facing.MulScalar(e.Radius*2)),
			nearPlane, r, gr, b)
	}
}

func entityColor(e game.EntityView) (uint8, uint8, uint8) {
	switch {
	case e.Kind == "player":
		return 64, 255, 64
	case !e.Grounded:
		return 255, 255, 64 // airborne: easy to spot a falling entity
	default:
		return 64, 160, 255
	}
}

func (g *Game) Draw(screen *ebiten.Image) {
	screen.WritePixels(g.Framebuffer.Pixels)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (screenWidth, screenHeight int) {
	return g.Framebuffer.Width, g.Framebuffer.Height
}

func main() {
	addr := flag.String("listen", "127.0.0.1:7777", "REPL socket address")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: esker [flags] [game directory]\n\n")
		fmt.Fprintf(os.Stderr, "The game directory holds maps/, textures/ and scripts/.\n")
		fmt.Fprintf(os.Stderr, "Defaults to %s.\n\nflags:\n", gamedir.Default)
		flag.PrintDefaults()
	}
	flag.Parse()

	// --- the game directory ------------------------------------------------
	//
	// Everything the game is made of comes from here: no asset path is hardcoded
	// in Go, so a different game is a different directory rather than a rebuild.

	dir, err := gamedir.Open(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	log.Println("game directory:", dir.Root())

	// --- the game ----------------------------------------------------------
	//
	// Build the Game BEFORE the kernel, because tuning registers pointers into
	// these structs. game must not be copied after this point — &game is what
	// RunGame gets, and the tuning pointers alias its fields.

	fb := render.NewFramebuffer(renderWidth, renderHeight)

	kernel := esk.NewKernel()
	host := game.NewHost(kernel, dir)
	host.InstallBuiltins()

	g := Game{
		Framebuffer:  fb,
		Viewport:     render.NewViewport(fb, 1),
		Ambient:      0.1,
		ShowEntities: false,
		Kernel:       kernel,
		Host:         host,
		Player: scene.Player{
			Camera: &scene.Camera{
				Perspective: 1.73,
			},
		},
	}

	// Register the Go variables scripts may change. These are POINTERS into
	// the live structs — (tune 'ambient 0.4) writes straight into g.Ambient
	// and the next frame renders with it.
	//
	// Registering up front is what makes a typo an error at the prompt instead
	// of a silent no-op. level.Gravity is safe to point at because the host
	// overwrites the level in place rather than replacing it.
	//
	// player-speed is deliberately NOT here any more. The player moves as a
	// script entity now, so its speed is the script global in tuning.lisp —
	// (set! player-speed 12) rather than (tune 'player-speed 12). Registering
	// both would give two names for one thing, and only one of them would work.
	level := host.Level()
	kernel.SetTuning(esk.NewTuning().
		Float("ambient", &g.Ambient).
		Float("fov", &g.Player.Camera.Perspective).
		Float("gravity", &level.Gravity).
		Bool("show-entities", &g.ShowEntities).
		// Movement feel. Nobody gets these right by reasoning about them, so
		// they are here to be dialled while walking around. They survive a
		// (load-map ...) — see Host.loadMap.
		Float("friction", &level.Move.Friction).
		Float("stop-speed", &level.Move.StopSpeed).
		Float("ground-accel", &level.Move.GroundAccel).
		Float("air-accel", &level.Move.AirAccel).
		Float("air-cap", &level.Move.AirWishSpeedCap))

	// Boot, not Run: the tick loop isn't running yet, so Run would block
	// forever waiting for a Tick that hasn't happened. Scripts load in the order
	// gamedir defines — constants, then definitions, then the scene that has
	// side effects.
	for _, path := range dir.BootScripts() {
		src, err := os.ReadFile(path)
		if err != nil {
			log.Printf("skipping %s: %v", path, err)
			continue
		}
		if _, err := kernel.Boot(string(src)); err != nil {
			log.Fatalf("%s: %v", path, err)
		}
		log.Println("loaded", path)
	}

	// --- dev surfaces ------------------------------------------------------

	server := esk.NewServer(kernel)
	actual, err := server.Listen(*addr)
	if err != nil {
		log.Fatal("listen:", err)
	}
	defer server.Close()
	fmt.Printf("repl listening on %s — connect with: nc %s\n",
		actual, strings.Replace(actual, ":", " ", 1))

	// http://localhost:6060/debug/pprof/
	go func() {
		log.Println(http.ListenAndServe("localhost:6060", nil))
	}()

	// The audio device comes up here rather than with the rest of the game
	// because it wants to exist for the life of the process, next to RunGame.
	g.Audio = newAudioSystem()

	ebiten.SetCursorMode(ebiten.CursorModeCaptured)
	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("esker — " + dir.Name())
	ebiten.SetTPS(ticksPerSecond)
	if err := ebiten.RunGame(&g); err != nil {
		log.Fatal(err)
	}
}
