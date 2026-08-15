package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"strings"

	_ "net/http/pprof"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/parsing"
	"forge.meech.cloud/ameech/esker/engine/render"
	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/engine/texture"
	"forge.meech.cloud/ameech/esker/esk"
	"github.com/hajimehoshi/ebiten/v2"
)

const (
	width          = 1280
	height         = 960
	ticksPerSecond = 60

	// Quake maps are in units where 32 ≈ 1 world unit here.
	mapScale = 32.0
)

type Game struct {
	TPS         int
	Framebuffer *render.Framebuffer
	Viewport    render.Viewport
	Player      scene.Player
	Level       *scene.Level
	Kernel      esk.Kernel

	// Pulled out of the render call so they can be tuned live.
	Ambient float64

	frame uint64
}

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
	effects, err := g.Kernel.Tick(&esk.Facts{
		DT:    1.0 / float64(ebiten.TPS()),
		Frame: g.frame,
		Input: g.readInput(),
	})
	if err != nil {
		fmt.Println("tick error:", err)
	}

	// 2. Apply effects — the only place scripts mutate engine state.
	for _, effect := range effects {
		//effect.Execute()
		effect.Describe()
	}

	// 3. Simulate. Player.Update reads Speed etc., which tuning may have just
	//    changed a few lines above.
	g.Player.Update(g.Level)

	// 4. Render.
	g.Framebuffer.Clear()

	vp := geometry.
		Perspective(g.Player.Camera.Perspective).
		MulMat4(g.Player.Camera.ViewMatrix())

	for i := range g.Level.Nodes {
		model := g.Level.Nodes[i].ModelMatrix()
		render.RenderMesh(
			g.Framebuffer,
			g.Viewport,
			g.Level.Nodes[i].Mesh,
			model,
			vp.MulMat4(model),
			g.Level.Lights,
			0.1,
		)
	}

	return nil
}

// readInput turns Ebitengine key state into logical actions. Scripts never see
// keycodes, so rebinding doesn't mean editing behavior scripts.
func (g *Game) readInput() esk.InputState {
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

	//in.Yaw = g.Player.Camera.Yaw
	//in.Pitch = g.Player.Camera.Pitch

	return in
}

func (g *Game) Draw(screen *ebiten.Image) {
	screen.WritePixels(g.Framebuffer.Pixels)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (screenWidth, screenHeight int) {
	return g.Framebuffer.Width, g.Framebuffer.Height
}

func main() {
	addr := flag.String("listen", "127.0.0.1:7777", "REPL socket address")
	flag.Parse()

	// --- assets -----------------------------------------------------------

	fb := render.NewFramebuffer(640, 480)
	vp := render.NewViewport(fb, 1)

	parsedMap, err := parsing.ParseMapFile("fixtures/maps/jrbase1.map")
	if err != nil {
		log.Fatal(err)
	}

	textureCache := texture.NewTextureCache("fixtures/textures")

	level, err := scene.LevelFromMap(parsedMap, textureCache)
	if err != nil {
		log.Fatal(err)
	}

	playerSpawn := geometry.Vec3{X: 0, Y: 0, Z: 0}
	for _, entity := range parsedMap.Entities {
		if entity.Properties["classname"] != "info_player_start" {
			continue
		}

		var x, y, z float64
		fmt.Sscanf(entity.Properties["origin"], "%f %f %f", &x, &y, &z)

		// Quake is Z-up; this engine is Y-up.
		playerSpawn = geometry.Vec3{
			X: x / mapScale,
			Y: z / mapScale,
			Z: -y / mapScale,
		}
	}

	// --- game -------------------------------------------------------------
	//
	// Build the Game BEFORE the kernel, because tuning registers pointers into
	// these structs. game must not be copied after this point — &game is what
	// RunGame gets, and the tuning pointers alias its fields.

	game := Game{
		Framebuffer: fb,
		Viewport:    vp,
		Ambient:     0.1,
		Player: scene.Player{
			Radius: 0.5,
			Speed:  0.15,
			Node: scene.Node{
				Position: playerSpawn,
			},
			Camera: &scene.Camera{
				Perspective: 1.73,
			},
		},
		Level: level,
	}

	// --- kernel -----------------------------------------------------------

	kernel := esk.NewKernel()
	game.Kernel = kernel

	// Register the Go variables scripts may change. These are POINTERS into
	// the live structs — (tune 'ambient 0.4) writes straight into game.Ambient
	// and the next frame renders with it.
	//
	// Registering up front is what makes a typo an error at the prompt instead
	// of a silent no-op.
	kernel.SetTuning(esk.NewTuning().
		Float("ambient", &game.Ambient).
		Float("fov", &game.Player.Camera.Perspective).
		Float("player-radius", &game.Player.Radius).
		Float("player-speed", &game.Player.Speed))
	// Add as you expose them:
	//   Float("gravity", &game.Level.Gravity).
	//   Bool("noclip", &game.Player.NoClip).

	// Boot, not Run: the tick loop isn't running yet, so Run would block
	// forever waiting for a Tick that hasn't happened.
	for _, path := range []string{"scripts/tuning.lisp", "scripts/behavior.lisp"} {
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

	ebiten.SetCursorMode(ebiten.CursorModeCaptured)
	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("esker")
	ebiten.SetTPS(ticksPerSecond)
	if err := ebiten.RunGame(&game); err != nil {
		log.Fatal(err)
	}
}

var _ = math.Pi
