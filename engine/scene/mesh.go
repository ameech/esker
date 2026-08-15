package scene

import (
	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/texture"
)

type Mesh struct {
	Vertices    []geometry.Vec3
	Faces       [][3]int
	Groups      []int
	UVs         [][3]geometry.Vec2
	Textures    []string
	TextureRefs []*texture.Texture
}
