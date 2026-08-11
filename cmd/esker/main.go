package main

import (
	"log"
	"math"

	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/render"
	"forge.meech.cloud/ameech/esker/scene"
	"github.com/hajimehoshi/ebiten/v2"
)

type Game struct {
	TPS         int
	Framebuffer *render.Framebuffer
	Viewport    render.Viewport

	angle float64
	teapot scene.Mesh
}

func (g *Game) Update() error {
	g.angle += 2 * math.Pi / 8 / 60 // quarter turn per second at 60 TPS

	// Clear framebuffer
	g.Framebuffer.Clear()

	// Run pipeline

	// Write pixels to Framebuffer.Pixels
	// m := &scene.Mesh{
	// 	Vertices: []geometry.Vec3{
	// 		{X: -0.5, Y: -0.5, Z: -0.5},
	// 		{X: 0.5, Y: -0.5, Z: -0.5},
	// 		{X: 0.5, Y: 0.5, Z: -0.5},
	// 		{X: -0.5, Y: 0.5, Z: -0.5},

	// 		{X: -0.5, Y: -0.5, Z: 0.5},
	// 		{X: 0.5, Y: -0.5, Z: 0.5},
	// 		{X: 0.5, Y: 0.5, Z: 0.5},
	// 		{X: -0.5, Y: 0.5, Z: 0.5},
	// 	},
	// 	Edges: [][2]int{
	// 		// Front
	// 		{0, 1},
	// 		{1, 2},
	// 		{2, 3},
	// 		{3, 0},

	// 		// Back
	// 		{4, 5},
	// 		{5, 6},
	// 		{6, 7},
	// 		{7, 4},

	// 		// Connect
	// 		{0, 4},
	// 		{1, 5},
	// 		{2, 6},
	// 		{3, 7},
	// 	},
	// }

	matrix := geometry.
		// Perspective(1.73)
		Perspective(1.73).
		MulMat4(geometry.Translate(0, -1, 7)).
		// MulMat4(geometry.Translate(math.Cos(g.angle), math.Sin(g.angle), 4)).
		MulMat4(geometry.RotationY(g.angle))

	render.RenderWireframe(g.Framebuffer, g.Viewport, &g.teapot, matrix)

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

	game := Game{
		Framebuffer: fb,
		Viewport:    vp,
		teapot: scene.CreateMeshFromObj("fixtures/meshes/teapot.obj"),
	}

	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("esker")
	ebiten.SetTPS(ticksPerSecond)
	if err := ebiten.RunGame(&game); err != nil {
		log.Fatal(err)
	}
}
