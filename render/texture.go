package render

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

type TextureCache struct {
	path string
	textures map[string]*Texture
	missing *Texture
}

func NewTextureCache(path string) *TextureCache {
	textures := make(map[string]*Texture)

	pix := make([]byte, 64*64*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = 255, 0, 255, 255
	}

	return &TextureCache{
		path: path,
		textures: textures,
		missing: &Texture{
			Width: 64,
			Height: 64,
			Pix: pix,
		},
	}
}

func (tc *TextureCache) Get(name string) *Texture {
	name = strings.ToLower(name)

	// fmt.Println(name)
	//
	if t, ok := tc.textures[name]; ok {
		return t
	}

	t, err := loadPNG(filepath.Join(tc.path, name + ".png"))
	if err != nil {
		t = tc.missing
	}

	tc.textures[name] = t // cache the miss too, so you don't retry every frame

	return t
}

type Texture struct {
    Width, Height int
    Pix           []byte  // RGBA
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
		Width: bounds.Dx(),
		Height: bounds.Dy(),
		Pix: rgba.Pix,
	}, nil
}
