package main

import (
	"fmt"
	"log"

	"net/http"
	_ "net/http/pprof"

	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/parsing"
	"forge.meech.cloud/ameech/esker/render"
	"forge.meech.cloud/ameech/esker/scene"
	"github.com/hajimehoshi/ebiten/v2"
)

type Game struct {
	TPS         int
	Framebuffer *render.Framebuffer
	Viewport    render.Viewport
	Player scene.Player
	Level *scene.Level

	lightAngle float64
}

func (g *Game) Update() error {
	g.Framebuffer.Clear()

	g.lightAngle += 0.02
	light := geometry.Vec3{
	    X: 0.3,
	    Y: -1,
	    Z: 0.2,
	}.Normalize()

	g.Player.Update(g.Level)

	vp := geometry.
	    Perspective(g.Player.Camera.Perspective).
	    MulMat4(g.Player.Camera.ViewMatrix())

	for i := range g.Level.Nodes {
		mvp := vp.MulMat4(g.Level.Nodes[i].ModelMatrix())

		render.RenderMesh(
			g.Framebuffer,
			g.Viewport,
			g.Level.Nodes[i].Mesh,
			g.Level.Nodes[i].ModelMatrix(),
			mvp,
			light,
			0.1,
		)
	}

	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	screen.WritePixels(g.Framebuffer.Pixels)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (screenWidth, screenHeight int) {
	return g.Framebuffer.Width, g.Framebuffer.Height
}

func main() {
	width := 1280
	height := 960
	ticksPerSecond := 60

	// http://localhost:6060/debug/pprof/
	go func() {
		log.Println(http.ListenAndServe("localhost:6060", nil))
	}()

	fb := render.NewFramebuffer(640, 480)
	vp := render.NewViewport(fb, 1)

	// roomMesh := scene.NewRoom(6, 6, 6)

	parsedMap, err := parsing.ParseMapFile("fixtures/maps/jrbase1.map")
	if err != nil {
		log.Fatal(err)
	}

	level, err := scene.LevelFromMap(parsedMap)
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

		playerSpawn = geometry.Vec3{
		    X: x / 32,
		    Y: z / 32,
		    Z: -y / 32,
		}
	}

	game := Game{
		Framebuffer: fb,
		Viewport:    vp,
		Player: scene.Player{
			Radius: 0.5,
			Node: scene.Node{
				Position: playerSpawn,
			},
			Camera: &scene.Camera{
				Perspective: 1.73,
			},
		},
		Level: level,
	}

	ebiten.SetCursorMode(ebiten.CursorModeCaptured)
	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("esker")
	ebiten.SetTPS(ticksPerSecond)
	if err := ebiten.RunGame(&game); err != nil {
		log.Fatal(err)
	}
}
