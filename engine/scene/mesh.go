package scene

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"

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

func CreateMeshFromObj(filename string) Mesh {
	file, err := os.Open(filename)
	if err != nil {
		log.Fatalf("error opening file: %s", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)

	var vertices []geometry.Vec3
	var faces [][3]int
	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "v") {
			var vertice geometry.Vec3
			_, err := fmt.Sscanf(line, "v %f %f %f", &vertice.X, &vertice.Y, &vertice.Z)
			if err != nil {
				log.Fatalf("error during file scanning: %s", err)
			}

			vertices = append(vertices, vertice)
			continue
		}

		if strings.HasPrefix(line, "f") {
			var face [3]int
			_, err := fmt.Sscanf(line, "f %d %d %d", &face[0], &face[1], &face[2])
			if err != nil {
				log.Fatalf("error during file scanning: %s", err)
			}

			faces = append(faces, [3]int{face[0] - 1, face[1] - 1, face[2] - 1})
		}
	}

	if err := scanner.Err(); err != nil {
		log.Fatalf("error during file scanning: %s", err)
	}

	return Mesh{
		Vertices: vertices,
		Faces:    faces,
	}
}
