package texture

import (
	"image"
	"image/draw"
	"image/png"
	"os"
)

type Texture struct {
	Width, Height int
	Pix           []byte // RGBA
}

func (t *Texture) Sample(u, v float64) (uint8, uint8, uint8) {
	x := int(u) % t.Width
	y := int(v) % t.Height

	if x < 0 {
		x += t.Width
	}

	if y < 0 {
		y += t.Height
	}

	i := (y*t.Width + x) * 4

	return t.Pix[i], t.Pix[i+1], t.Pix[i+2]
}

func loadPNG(path string) (*Texture, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	img, err := png.Decode(file)
	if err != nil {
		return nil, err
	}

	bounds := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, bounds.Min, draw.Src)

	return &Texture{
		Width:  bounds.Dx(),
		Height: bounds.Dy(),
		Pix:    rgba.Pix,
	}, nil
}

// Solid is a one-pixel texture. Anything drawn with it is a flat colour that
// still goes through the normal lit, textured path — which is what a mesh nobody
// has made art for needs.
func Solid(r, g, b uint8) *Texture {
	return &Texture{Width: 1, Height: 1, Pix: []byte{r, g, b, 255}}
}
