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
	cube scene.Mesh
	teapot scene.Mesh
}

func (g *Game) Update() error {
	g.angle += 2 * math.Pi / 8 / 60 // quarter turn per second at 60 TPS

	// Clear framebuffer
	g.Framebuffer.Clear()

	// Run pipeline

	// Write pixels to Framebuffer.Pixels
	cubeMatrix := geometry.
		Perspective(1.73).
		// MulMat4(geometry.Translate(math.Cos(g.angle), math.Sin(g.angle), 4)).
		MulMat4(geometry.Translate(2, 2, 6)).
		MulMat4(geometry.RotationY(g.angle))


	render.RenderWireframe(g.Framebuffer, g.Viewport, &g.cube, cubeMatrix)

	teapotMatrix := geometry.
		Perspective(1.73).
		MulMat4(geometry.Translate(-2, -2, 12)).
		MulMat4(geometry.RotationY(-g.angle))

	render.RenderWireframe(g.Framebuffer, g.Viewport, &g.teapot, teapotMatrix)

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
		cube: scene.CreateMeshFromObj("fixtures/meshes/cube.obj"),
		teapot: scene.CreateMeshFromObj("fixtures/meshes/teapot.obj"),
	}

	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("esker")
	ebiten.SetTPS(ticksPerSecond)
	if err := ebiten.RunGame(&game); err != nil {
		log.Fatal(err)
	}
}
