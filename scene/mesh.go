package scene

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"

	"forge.meech.cloud/ameech/esker/geometry"
)

type Mesh struct {
	Vertices []geometry.Vec3
	Edges    [][3]int
}

func CreateMeshFromObj(filename string) Mesh {
	file, err := os.Open(filename)
	if err != nil {
		log.Fatalf("error opening file: %s", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)

	var vertices []geometry.Vec3
	var edges [][3]int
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
			var edge [3]int
			// Skipping Z for now -- actually these are faces, triangles to be exact
			_, err := fmt.Sscanf(line, "f %d %d %d", &edge[0], &edge[1], &edge[2])
			if err != nil {
				log.Fatalf("error during file scanning: %s", err)
			}

			edges = append(edges, [3]int{edge[0]-1, edge[1]-1, edge[2]-1})
		}
	}

	if err := scanner.Err(); err != nil {
		log.Fatalf("error during file scanning: %s", err)
	}

	return Mesh{
		Vertices: vertices,
		Edges: edges,
	}
}
