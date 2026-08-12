package texture

import (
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

	files, err := os.ReadDir(path)
	if err != nil {
		return nil
	}

	for _, file := range files {
		if file.IsDir() {
			continue
		}

		fileName := file.Name()

		if !strings.Contains(fileName, ".png") {
			continue
		}

		strippedFileName := strings.TrimSuffix(fileName, ".png")

		loadedTexture, err := loadPNG(filepath.Join(path, fileName))
		if err != nil {
			continue
		}

		textures[strippedFileName] = loadedTexture
	}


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
	if t, ok := tc.textures[name]; ok {
		return t
	}

	return tc.missing
}
