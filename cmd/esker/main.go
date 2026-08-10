package main

import (
	"log"

	"forge.meech.cloud/ameech/esker/render"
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
	// g.Framebuffer.SetPixel(0, 0, 0, 255, 0)

	// Vertical
	g.Framebuffer.DrawLine(g.Framebuffer.Width / 2, 0, g.Framebuffer.Width / 2, g.Framebuffer.Height, 0, 255, 0)

	// Horizontal
	g.Framebuffer.DrawLine(0, g.Framebuffer.Height / 2, g.Framebuffer.Width, g.Framebuffer.Height / 2, 0, 255, 0)

	// Left to right diagonal
	g.Framebuffer.DrawLine(0, 0, g.Framebuffer.Width, g.Framebuffer.Height, 0, 255, 0)

	// Right to left diagonal
	g.Framebuffer.DrawLine(0, g.Framebuffer.Height, g.Framebuffer.Width, 0, 0, 255, 0)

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

	fb := render.NewFramebuffer(320, 240)

	game := Game{
		Framebuffer: fb,
	}

	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("esker")
	if err := ebiten.RunGame(&game); err != nil {
		log.Fatal(err)
	}
}
