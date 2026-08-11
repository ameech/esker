package main

import (
	"log"
	"math"

	"net/http"
	_ "net/http/pprof"

	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/render"
	"forge.meech.cloud/ameech/esker/scene"
	"github.com/hajimehoshi/ebiten/v2"
)

type Game struct {
	TPS         int
	Framebuffer *render.Framebuffer
	Viewport    render.Viewport
	Camera scene.Camera

	nodes []scene.Node
	lightAngle float64
}

func (g *Game) Update() error {
	g.Framebuffer.Clear()

	g.lightAngle += 0.02
	light := geometry.Vec3{
	    X: math.Sin(g.lightAngle),
	    Y: -0.5,
	    Z: math.Cos(g.lightAngle),
	}.Normalize()

	g.Camera.Update()

	vp := geometry.
		Perspective(g.Camera.Perspective).
		MulMat4(g.Camera.ViewMatrix())

	for i := range g.nodes {
		mvp := vp.MulMat4(g.nodes[i].ModelMatrix())

		render.RenderMesh(
			g.Framebuffer,
			g.Viewport,
			g.nodes[i].Mesh,
			g.nodes[i].ModelMatrix(),
			mvp,
			light,
			// 0.1,
			1.0,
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

	teapotMesh := scene.CreateMeshFromObj("fixtures/meshes/teapot.obj")

	game := Game{
		Framebuffer: fb,
		Viewport:    vp,
		Camera: scene.Camera{
			Perspective: 1.73,
			Sensitivity: 0.002,
			Node: scene.Node{
				Position: geometry.Vec3{X: 0, Y: 0, Z: 5},
				Rotation: geometry.Vec3{X: 0, Y: 0, Z: 0},
			},
		},
		nodes: []scene.Node{
			{
				Mesh: &teapotMesh,
				Position: geometry.Vec3{X: 0, Y: 0, Z: 2},
				Scale: geometry.Vec3{X: 0.25, Y: 0.25, Z: 0.25},
			},
		},
	}

	ebiten.SetCursorMode(ebiten.CursorModeCaptured)
	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("esker")
	ebiten.SetTPS(ticksPerSecond)
	if err := ebiten.RunGame(&game); err != nil {
		log.Fatal(err)
	}
}
