package scene

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"forge.meech.cloud/ameech/esker/geometry"
	"forge.meech.cloud/ameech/esker/parsing"
	"forge.meech.cloud/ameech/esker/texture"
)

const (
	// brushEpsilon compares a determinant built from unit normals, so it is
	// dimensionless and stays small regardless of how large the map is.
	brushEpsilon = 1e-5

	// pointEpsilon compares distances in world units. Quake coordinates sit on
	// an integer grid and span thousands of units, so accumulated error in the
	// plane intersections is far larger than brushEpsilon would allow.
	pointEpsilon = 0.01
)

// quakeScale converts Quake units to meters (Quake is roughly 32 units/meter).
const quakeScale = 32

const skin = 0.01

type Plane struct {
	Normal geometry.Vec3
	D      float64
}

type Collider struct {
    Planes []Plane
}

type Light struct {
	Position geometry.Vec3
	Brightness float64
	BrightnessSquared float64
}

type Level struct {
	Nodes  []Node
	Colliders []Collider
	Lights []Light
}

func (l *Level) GenerateColliders() {
    l.Colliders = nil
    for i := range l.Nodes {
        n := l.Nodes[i]
        model := n.ModelMatrix()

        var c Collider
        for _, face := range n.Mesh.Faces {
            v0 := model.MulVec4(n.Mesh.Vertices[face[0]].Point()).Vec3()
            v1 := model.MulVec4(n.Mesh.Vertices[face[1]].Point()).Vec3()
            v2 := model.MulVec4(n.Mesh.Vertices[face[2]].Point()).Vec3()

            normal := v1.Sub(v0).Cross(v2.Sub(v0)).Normalize()
            c.Planes = append(c.Planes, Plane{Normal: normal, D: normal.Dot(v0)})
        }
        l.Colliders = append(l.Colliders, c)
    }
}

func (l *Level) Resolve(pos geometry.Vec3, radius float64) (geometry.Vec3, bool, bool) {
	// Not sure if this does anything
	r := radius + skin

	pushed := false
    grounded := false
    for range 4 {
        for _, c := range l.Colliders {
            // Find the plane you're least deep into.
            maxDist := math.Inf(-1)
            var best Plane
            for _, p := range c.Planes {
                d := p.Normal.Dot(pos) - p.D
                if d > maxDist {
                    maxDist, best = d, p
                }
            }

            if maxDist > r {
                continue // outside this brush entirely
            }

            pos = pos.Add(best.Normal.MulScalar(r - maxDist))
            if best.Normal.Y > 0.7 {
                grounded = true
            }
            pushed = true
        }
    }

    return pos, grounded, pushed
}

// nonSolidTextures mark brushes that exist for the compiler or the physics
// system but are never drawn.
var nonSolidTextures = map[string]bool{
	"CLIP":    true,
	"TRIGGER": true,
	"SKIP":    true,
	"HINT":    true,
}

// isSolid reports whether a brush should be rendered. Quake textures its
// non-solid brushes uniformly, so the first face is enough to classify one.
func isSolid(b parsing.Brush) bool {
	if len(b.Faces) == 0 {
		return false
	}
	return !nonSolidTextures[strings.ToUpper(b.Faces[0].Texture)]
}

// LevelFromMap builds renderable geometry from the world brushes of a parsed
// map. Brush entities (doors, platforms, triggers) are skipped — they need
// their own handling rather than being baked into the world.
func LevelFromMap(mf *parsing.MapFile, textureCache *texture.TextureCache) (*Level, error) {
	var nodes []Node
	var lights []Light

	for _, entity := range mf.Entities {
		if entity.Properties["classname"] == "light" {
			var x, y, z float64
			fmt.Sscanf(entity.Properties["origin"], "%f %f %f", &x, &y, &z)

			brightness, err := strconv.Atoi(entity.Properties["light"])
			if err != nil {
				brightness = 200
			}

			scaledBrightness := float64(brightness) / quakeScale

			lights = append(lights, Light{
				Position: quakeToEsker(geometry.Vec3{
					X: x,
					Y: y,
					Z: z,
				}),
				Brightness: scaledBrightness,
				BrightnessSquared: scaledBrightness * scaledBrightness,
			})
		}

		// if entity.Properties["classname"] != "worldspawn" && entity.Properties["classname"] != "func_button" {
		allowedClassNames := []string{
			"worldspawn",
			"func_button",
			// "func_door",
			"func_plat",
			"func_door_secret",
			"trigger_once",
		}
		allowed := false

		for _, acn := range allowedClassNames {
			if entity.Properties["classname"] == acn {
				allowed = true
				continue
			}

		}

		fmt.Println(entity.Properties["classname"])

		if !allowed {
			continue
		}

		// if entity.Properties["classname"] != "worldspawn" {
		// 	continue
		// }

		for _, brush := range entity.Brushes {
			if !isSolid(brush) {
				continue
			}

			mesh, err := BrushToMesh(brush, textureCache)
			if err != nil {
				// A degenerate brush is not worth failing the whole load over.
				continue
			}

			// Quake is Z-up and ~32 units to the meter; Esker is Y-up in meters.
			for i := range mesh.Vertices {
				v := mesh.Vertices[i]
				mesh.Vertices[i] = geometry.Vec3{
					X: v.X / quakeScale,
					Y: v.Z / quakeScale,
					Z: -v.Y / quakeScale,
				}
			}

			nodes = append(nodes, Node{
				Mesh:  mesh,
				Scale: geometry.Vec3{X: 1, Y: 1, Z: 1},
			})
		}
	}

	if len(nodes) == 0 {
		return nil, fmt.Errorf("map contained no renderable world brushes")
	}

	level := &Level{
		Nodes: nodes,
		Lights: lights,
	}
	level.GenerateColliders()

	return level, nil
}

// BrushToMesh converts a convex brush (an intersection of half-spaces) into
// renderable triangles.
//
// The .map file never stores vertices — only planes. Every corner of the solid
// is a point where three of those planes meet, so we solve every triple,
// discard the intersections that fall outside the brush, then reassemble the
// survivors into faces.
func BrushToMesh(b parsing.Brush, textureCache *texture.TextureCache) (*Mesh, error) {
	if len(b.Faces) < 4 {
		return nil, fmt.Errorf("brush needs at least 4 faces, got %d", len(b.Faces))
	}

	// 1. Planes.
	planes := make([]Plane, len(b.Faces))
	for i, f := range b.Faces {
		n := f.P3.Sub(f.P1).Cross(f.P2.Sub(f.P1)).Normalize()
		planes[i] = Plane{Normal: n, D: n.Dot(f.P1)}
	}

	// 2 & 3. Every triple of planes meets at a point; keep the ones that are
	// inside (or on) all the others.
	type corner struct {
		pos   geometry.Vec3
		faces []int
	}
	var corners []corner

	for i := 0; i < len(planes); i++ {
		for j := i + 1; j < len(planes); j++ {
			for k := j + 1; k < len(planes); k++ {
				p, ok := intersectThree(planes[i], planes[j], planes[k])
				if !ok {
					continue // parallel or coincident
				}
				if !insideBrush(p, planes) {
					continue
				}

				// Several triples land on the same corner; merge them so each
				// corner records every face it touches.
				merged := false
				for c := range corners {
					if corners[c].pos.Sub(p).Length() < pointEpsilon {
						corners[c].faces = append(corners[c].faces, i, j, k)
						merged = true
						break
					}
				}
				if !merged {
					corners = append(corners, corner{pos: p, faces: []int{i, j, k}})
				}
			}
		}
	}

	if len(corners) < 4 {
		return nil, fmt.Errorf("brush produced only %d corners", len(corners))
	}

	mesh := &Mesh{}
	for _, c := range corners {
		mesh.Vertices = append(mesh.Vertices, c.pos)
	}

	// 4. Group corners by the face they lie on.
	for pi, plane := range planes {
		var onFace []int
		for vi, c := range corners {
			if math.Abs(plane.Normal.Dot(c.pos)-plane.D) < pointEpsilon {
				onFace = append(onFace, vi)
			}
		}
		if len(onFace) < 3 {
			continue // face got clipped away entirely
		}

		// 5. Sort into winding order around the face's centroid.
		sortAroundNormal(onFace, mesh.Vertices, plane.Normal)

		// 6. Fan-triangulate.
		for t := 1; t < len(onFace)-1; t++ {
			idx := [3]int{onFace[0], onFace[t], onFace[t+1]}

			textureName := strings.ToLower(b.Faces[pi].Texture)

			mesh.Faces = append(mesh.Faces, idx)
			mesh.Groups = append(mesh.Groups, pi)
			mesh.Textures = append(mesh.Textures, textureName)
			mesh.TextureRefs = append(mesh.TextureRefs, textureCache.Get(textureName))

			var uvs [3]geometry.Vec2
			for k, vi := range idx {
				uvs[k] = computeUV(mesh.Vertices[vi], plane.Normal, b.Faces[pi])
			}

			mesh.UVs = append(mesh.UVs, uvs)
		}
	}

	return mesh, nil
}

func computeUV(vertex, normal geometry.Vec3, face parsing.MapFace) geometry.Vec2 {
	// Get dominant axis
	nX, nY, nZ := math.Abs(normal.X), math.Abs(normal.Y), math.Abs(normal.Z)

	var uv geometry.Vec2
	switch {
	case nX > nY && nX > nZ:
		uv = geometry.Vec2{X: vertex.Y, Y: vertex.Z}
	case nY > nZ:
		uv = geometry.Vec2{X: vertex.X, Y: vertex.Z}
	default:
		uv = geometry.Vec2{X: vertex.X, Y: vertex.Y}
	}

	// Rotate(u, v) by face.Rotation degrees - convert to radians, standard 2D rotation
	// TODO: create a rotation method for vec2
	uv = uv.Rotate(face.Rotation)

	// Divide by scale u /= face.uScale, same for v, watch for zero, Quake writes 1 by default malformed maps happen
	us, vs := face.UScale, face.VScale
	if us == 0 {
		us = 1
	}
	if vs == 0 {
		vs = 1
	}

	uv = uv.Divide(geometry.Vec2{
		X: us,
		Y: vs,
	})

	// Add offset u += face.UOffset, v += face.VOffset
	uv = uv.Add(geometry.Vec2{
		X: face.UOffset,
		Y: face.VOffset,
	})

	return uv
}

// intersectThree solves the 3x3 system for the point where three planes meet,
// using Cramer's rule. The determinant is zero when the normals are coplanar,
// which means the planes share a line (or are parallel) rather than a point.
func intersectThree(a, b, c Plane) (geometry.Vec3, bool) {
	bc := b.Normal.Cross(c.Normal)
	det := a.Normal.Dot(bc)
	if math.Abs(det) < brushEpsilon {
		return geometry.Vec3{}, false
	}

	ca := c.Normal.Cross(a.Normal)
	ab := a.Normal.Cross(b.Normal)

	p := bc.MulScalar(a.D).
		Add(ca.MulScalar(b.D)).
		Add(ab.MulScalar(c.D)).
		MulScalar(1 / det)

	return p, true
}

// insideBrush reports whether p is on the solid side of every plane. Normals
// point outward, so a point inside has a non-positive signed distance to all
// of them.
func insideBrush(p geometry.Vec3, planes []Plane) bool {
	for _, pl := range planes {
		if pl.Normal.Dot(p)-pl.D > pointEpsilon {
			return false
		}
	}
	return true
}

// sortAroundNormal orders coplanar vertex indices by their angle around the
// centroid, so they trace the face's boundary instead of zig-zagging across it.
func sortAroundNormal(idx []int, verts []geometry.Vec3, normal geometry.Vec3) {
	centroid := geometry.Vec3{}
	for _, i := range idx {
		centroid = centroid.Add(verts[i])
	}
	centroid = centroid.MulScalar(1 / float64(len(idx)))

	// Build any 2D basis lying in the plane.
	u := geometry.Vec3{X: 1}
	if math.Abs(normal.X) > 0.9 {
		u = geometry.Vec3{Y: 1}
	}
	u = u.Sub(normal.MulScalar(normal.Dot(u))).Normalize()
	v := normal.Cross(u)

	sort.Slice(idx, func(a, b int) bool {
		ra := verts[idx[a]].Sub(centroid)
		rb := verts[idx[b]].Sub(centroid)
		return math.Atan2(ra.Dot(v), ra.Dot(u)) < math.Atan2(rb.Dot(v), rb.Dot(u))
	})
}

func quakeToEsker(v geometry.Vec3) geometry.Vec3 {
    return geometry.Vec3{
        X: v.X / quakeScale,
        Y: v.Z / quakeScale,
        Z: -v.Y / quakeScale,
    }
}
