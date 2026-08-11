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
	meshes []scene.Mesh
}

func (g *Game) Update() error {
	g.angle += 2 * math.Pi / 8 / 60 // quarter turn per second at 60 TPS

	// Clear framebuffer
	g.Framebuffer.Clear()

	// Run pipeline

	for i, m := range g.meshes {
		matrix := geometry.
			Perspective(1.73).
			MulMat4(geometry.Translate(float64(i) * 0.5, float64(i) * 0.5, 5))

		render.RenderWireframe(g.Framebuffer, g.Viewport, &m, matrix)
	}

	// Write pixels to Framebuffer.Pixels
	// cubeMatrix := geometry.
		// Perspective(1.73).
		// MulMat4(geometry.Translate(math.Cos(g.angle), math.Sin(g.angle), 4)).
		// MulMat4(geometry.Translate(0, 0, 6))
		// MulMat4(geometry.RotationY(g.angle))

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
		meshes: []scene.Mesh{
			scene.CreateMeshFromObj("fixtures/meshes/triangle.obj"),
			scene.CreateMeshFromObj("fixtures/meshes/triangle2.obj"),
		},
	}

	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("esker")
	ebiten.SetTPS(ticksPerSecond)
	if err := ebiten.RunGame(&game); err != nil {
		log.Fatal(err)
	}
}
