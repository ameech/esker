package main

import (
	"log"

	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/render"
	"forge.meech.cloud/ameech/esker/scene"
	"github.com/hajimehoshi/ebiten/v2"
)

type Game struct {
	TPS         int
	Framebuffer *render.Framebuffer
	Viewport    render.Viewport

	nodes []scene.Node
}

func (g *Game) Update() error {
	// Clear framebuffer
	g.Framebuffer.Clear()

	// Run pipeline
	vp := geometry.Perspective(1.73).MulMat4(geometry.Translate(geometry.Vec3{X: 0, Y: 0, Z: 6}))

	for i := range g.nodes {
		mvp := vp.MulMat4(g.nodes[i].ModelMatrix())

		render.RenderMesh(g.Framebuffer, g.Viewport, g.nodes[i].Mesh, mvp)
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

	fb := render.NewFramebuffer(640, 480)
	vp := render.NewViewport(fb, 1)

	teapotMesh := scene.CreateMeshFromObj("fixtures/meshes/teapot.obj")

	game := Game{
		Framebuffer: fb,
		Viewport:    vp,
		nodes: []scene.Node{
			{
				Mesh: &teapotMesh,
				Position: geometry.Vec3{X: 0, Y: 0, Z: 0},
				Scale: geometry.Vec3{X: 0.25, Y: 0.25, Z: 0.25},
			},
		},
	}

	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("esker")
	ebiten.SetTPS(ticksPerSecond)
	if err := ebiten.RunGame(&game); err != nil {
		log.Fatal(err)
	}
}
