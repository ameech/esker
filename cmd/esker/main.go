package main

import (
	"log"

	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/render"
	"forge.meech.cloud/ameech/esker/scene"
	"github.com/hajimehoshi/ebiten/v2"
)

type Game struct {
	Framebuffer *render.Framebuffer
}

func (g *Game) Update() error {
	// Clear framebuffer
	g.Framebuffer.Clear()

	// Run pipeline

	// Write pixels to Framebuffer.Pixels
	m := &scene.Mesh{
		Vertices: []geometry.Vec3{
			{X: 20, Y: 20, Z: 0},
			{X: 20, Y: 40, Z: 0},
			{X: 40, Y: 40, Z: 0},
			{X: 40, Y: 20, Z: 0},
		},
		Edges: [][2]int{
			{0, 1},
			{1, 2},
			{2, 3},
			{3, 0},
		},
	}

	render.RenderWireframe(g.Framebuffer, m, geometry.Identity4())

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

	fb := render.NewFramebuffer(640, 480)

	game := Game{
		Framebuffer: fb,
	}

	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("esker")
	if err := ebiten.RunGame(&game); err != nil {
		log.Fatal(err)
	}
}
