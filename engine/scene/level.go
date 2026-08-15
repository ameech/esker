package scene

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/parsing"
	"forge.meech.cloud/ameech/esker/engine/texture"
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

	// Min and Max bound the brush, for rejecting it without touching its planes.
	// A brush is an intersection of half-spaces, which says nothing about where
	// it is until you intersect them — so the bounds come from the mesh the
	// brush was built from and are computed once, at load.
	//
	// HasBounds distinguishes "bounds not computed" from a legitimately
	// zero-sized box. Colliders built by hand (tests) leave it false and are
	// always tested, which is slow and correct.
	Min, Max  geometry.Vec3
	HasBounds bool
}

// reaches reports whether a sphere could possibly touch this brush.
func (c *Collider) reaches(p geometry.Vec3, radius float64) bool {
	if !c.HasBounds {
		return true
	}
	return p.X+radius >= c.Min.X && p.X-radius <= c.Max.X &&
		p.Y+radius >= c.Min.Y && p.Y-radius <= c.Max.Y &&
		p.Z+radius >= c.Min.Z && p.Z-radius <= c.Max.Z
}

// overlapsBox reports whether this brush could intersect an axis-aligned box.
func (c *Collider) overlapsBox(lo, hi geometry.Vec3) bool {
	if !c.HasBounds {
		return true
	}
	return hi.X >= c.Min.X && lo.X <= c.Max.X &&
		hi.Y >= c.Min.Y && lo.Y <= c.Max.Y &&
		hi.Z >= c.Min.Z && lo.Z <= c.Max.Z
}

type Light struct {
	Position          geometry.Vec3
	Brightness        float64
	BrightnessSquared float64
}

// DefaultGravity is in m/s². It is well above Earth's 9.8: Quake ran at 800
// units/s² over 32 units to the meter, and this is the value the movement was
// actually tuned against. Gravity that reads "correct" on paper feels floaty.
const DefaultGravity = 54.0

type Level struct {
	Nodes     []Node
	Colliders []Collider
	Lights    []Light

	// Gravity is the single downward acceleration for everything in the level —
	// the Go-side Player and script-driven entities both read it, so there is one
	// number to tune rather than one per movement system.
	Gravity float64

	// PlayerStart is info_player_start, already converted to engine space. Zero
	// if the map doesn't declare one.
	PlayerStart geometry.Vec3

	// Move holds the movement feel knobs, here so they survive a map load and
	// can be tuned live.
	Move MoveParams

	// Entities are the map's point entities — monsters, items, spawn points —
	// converted to engine space but otherwise uninterpreted. The engine has no
	// idea what a monster_army is; scripts do.
	Entities []MapEntity

	// scratch backs the broadphase candidate list, reused between calls so that
	// collision queries don't allocate. Not safe for concurrent use — the whole
	// simulation runs on the tick goroutine.
	scratch []*Collider
}

// MapEntity is a placed thing from the .map file. It carries the classname
// verbatim so that adding a new kind of monster is a script change rather than
// a Go change.
type MapEntity struct {
	Classname string
	Origin    geometry.Vec3
	Yaw       float64 // radians, already in engine convention
}

func (l *Level) GenerateColliders() {
	l.Colliders = nil
	for i := range l.Nodes {
		n := l.Nodes[i]
		model := n.ModelMatrix()

		c := Collider{
			Min:       geometry.Vec3{X: math.Inf(1), Y: math.Inf(1), Z: math.Inf(1)},
			Max:       geometry.Vec3{X: math.Inf(-1), Y: math.Inf(-1), Z: math.Inf(-1)},
			HasBounds: true,
		}

		for _, face := range n.Mesh.Faces {
			v0 := model.MulVec4(n.Mesh.Vertices[face[0]].Point()).Vec3()
			v1 := model.MulVec4(n.Mesh.Vertices[face[1]].Point()).Vec3()
			v2 := model.MulVec4(n.Mesh.Vertices[face[2]].Point()).Vec3()

			for _, v := range [3]geometry.Vec3{v0, v1, v2} {
				c.Min = geometry.Vec3{X: min(c.Min.X, v.X), Y: min(c.Min.Y, v.Y), Z: min(c.Min.Z, v.Z)}
				c.Max = geometry.Vec3{X: max(c.Max.X, v.X), Y: max(c.Max.Y, v.Y), Z: max(c.Max.Z, v.Z)}
			}

			normal := v1.Sub(v0).Cross(v2.Sub(v0)).Normalize()
			c.Planes = append(c.Planes, Plane{Normal: normal, D: normal.Dot(v0)})
		}

		// The renderer needs the same box, for frustum culling. Computing it
		// here rather than in a second pass is free: this loop already
		// transformed every vertex.
		l.Nodes[i].Min, l.Nodes[i].Max = c.Min, c.Max
		l.Nodes[i].HasBounds = len(n.Mesh.Faces) > 0

		l.Colliders = append(l.Colliders, c)
	}
}

// AssignLights gives each node the lights that can actually reach it.
//
// The per-face loop still rejects on distance, so this changes nothing about the
// image — it just stops asking the same question 198 times per face when the
// answer was settled at load. Requires node bounds, so call it after
// GenerateColliders.
func (l *Level) AssignLights() {
	for i := range l.Nodes {
		n := &l.Nodes[i]
		n.Lights = n.Lights[:0]

		if !n.HasBounds {
			n.Lights = append(n.Lights, l.Lights...)
			continue
		}
		for _, light := range l.Lights {
			if boxReachedBySphere(n.Min, n.Max, light.Position, light.Brightness) {
				n.Lights = append(n.Lights, light)
			}
		}
	}
}

// LightsNear collects the lights reaching a box, for things that aren't level
// geometry and so have no precomputed list — entities, which move. out is
// reused to keep this off the allocator in the render loop.
func (l *Level) LightsNear(min, max geometry.Vec3, out []Light) []Light {
	out = out[:0]
	for _, light := range l.Lights {
		if boxReachedBySphere(min, max, light.Position, light.Brightness) {
			out = append(out, light)
		}
	}
	return out
}

// boxReachedBySphere is the standard closest-point test: clamp the centre into
// the box and measure what's left.
func boxReachedBySphere(min, max, center geometry.Vec3, radius float64) bool {
	closest := geometry.Vec3{
		X: math.Max(min.X, math.Min(center.X, max.X)),
		Y: math.Max(min.Y, math.Min(center.Y, max.Y)),
		Z: math.Max(min.Z, math.Min(center.Z, max.Z)),
	}
	d := closest.Sub(center)
	return d.Dot(d) <= radius*radius
}

func (l *Level) Resolve(pos geometry.Vec3, radius float64) (geometry.Vec3, bool, bool) {
	// Not sure if this does anything
	r := radius + skin

	// Broadphase. Without it this walks every brush in the level four times over
	// — on a real map that is ~1178 brushes of six planes each, per call, and
	// every entity makes several calls a frame. It was 80% of the frame.
	//
	// The candidate set is gathered ONCE rather than re-tested on each
	// relaxation pass. Resolve only ever pushes a body outward by at most r, so
	// padding the query by that much keeps anything that could come into range
	// during those passes.
	candidates := l.nearby(pos, r*2)

	pushed := false
	grounded := false
	for range 4 {
		for _, c := range candidates {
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

// nearby collects the brushes a sphere could touch. The returned slice is
// scratch owned by the Level, so it is valid only until the next call — Resolve
// runs several times per entity per frame and allocating here showed up in the
// profile.
//
// This is a linear scan with an AABB test, which is enough at this scale: the
// test is six comparisons against a couple of thousand brushes. A BSP tree is
// the real answer and is on the roadmap for draw order anyway; when it exists,
// this is the call site that should use it.
func (l *Level) nearby(pos geometry.Vec3, radius float64) []*Collider {
	l.scratch = l.scratch[:0]
	for i := range l.Colliders {
		// Indexed, and stored by pointer: a Collider is big enough that copying
		// one per candidate showed up in the profile as duffcopy.
		c := &l.Colliders[i]
		if c.reaches(pos, radius) {
			l.scratch = append(l.scratch, c)
		}
	}
	return l.scratch
}

// SegmentBlocked reports whether the segment a→b passes through level geometry.
// This is the line-of-sight test: can one thing see another, or is there a wall
// in the way.
//
// Each collider is convex — an intersection of half-spaces — which makes this
// the standard parametric clip: walk the planes narrowing the interval of the
// segment that could be inside the brush, and if the interval survives, the
// segment hits it. Convexity is what makes this cheap; it is also why brushes
// are stored as planes rather than triangles.
func (l *Level) SegmentBlocked(a, b geometry.Vec3) bool {
	d := b.Sub(a)

	// Broadphase against the segment's own bounding box. Sight lines are long,
	// so this rejects less than the sphere test does, but a line across a room
	// still misses most of the level.
	lo := geometry.Vec3{X: min(a.X, b.X), Y: min(a.Y, b.Y), Z: min(a.Z, b.Z)}
	hi := geometry.Vec3{X: max(a.X, b.X), Y: max(a.Y, b.Y), Z: max(a.Z, b.Z)}

	for i := range l.Colliders {
		c := &l.Colliders[i]
		if len(c.Planes) == 0 || !c.overlapsBox(lo, hi) {
			continue
		}
		if segmentHitsBrush(a, d, c.Planes) {
			return true
		}
	}
	return false
}

func segmentHitsBrush(a, d geometry.Vec3, planes []Plane) bool {
	enter, exit := 0.0, 1.0

	for _, p := range planes {
		// Plane normals point OUT of the brush, so "inside" is dist <= 0.
		dist := p.Normal.Dot(a) - p.D
		denom := p.Normal.Dot(d)

		if denom == 0 {
			// Parallel to this plane: either wholly inside it or wholly out.
			if dist > 0 {
				return false
			}
			continue
		}

		t := -dist / denom
		if denom < 0 {
			enter = max(enter, t) // crossing inward
		} else {
			exit = min(exit, t) // crossing outward
		}
		if enter > exit {
			return false
		}
	}
	return true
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

	var playerStart geometry.Vec3
	var placed []MapEntity

	for _, entity := range mf.Entities {
		// Every point entity is collected, whatever it is. Filtering by a list
		// of known classnames would mean editing Go to place a new kind of
		// monster, which is exactly the coupling the scripting layer exists to
		// avoid.
		if origin, ok := entity.Properties["origin"]; ok {
			var x, y, z float64
			if _, err := fmt.Sscanf(origin, "%f %f %f", &x, &y, &z); err == nil {
				placed = append(placed, MapEntity{
					Classname: entity.Properties["classname"],
					Origin:    quakeToEsker(geometry.Vec3{X: x, Y: y, Z: z}),
					Yaw:       quakeAngleToYaw(entity.Properties["angle"]),
				})
			}
		}

		if entity.Properties["classname"] == "info_player_start" {
			var x, y, z float64
			fmt.Sscanf(entity.Properties["origin"], "%f %f %f", &x, &y, &z)
			playerStart = quakeToEsker(geometry.Vec3{X: x, Y: y, Z: z})
		}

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
				Brightness:        scaledBrightness,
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

		if !allowed {
			continue
		}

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
		Nodes:       nodes,
		Lights:      lights,
		Gravity:     DefaultGravity,
		Move:        DefaultMoveParams(),
		PlayerStart: playerStart,
		Entities:    placed,
	}
	level.GenerateColliders()
	level.AssignLights()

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

// quakeAngleToYaw converts a Quake "angle" key to this engine's yaw.
//
// Quake measures degrees counter-clockwise about its up axis with 0 facing +X.
// Here yaw rotates about +Y and forward is -Z, so RotationY(yaw) maps (0,0,-1)
// to (-sin, 0, -cos) — solving that against Quake's (cos θ, -sin θ) in engine
// space gives the atan2 below.
func quakeAngleToYaw(angle string) float64 {
	deg, err := strconv.ParseFloat(strings.TrimSpace(angle), 64)
	if err != nil {
		return 0
	}
	// Quake also uses -1 and -2 for "look up" and "look down", which have no
	// yaw meaning.
	if deg < 0 {
		return 0
	}
	r := deg * math.Pi / 180
	return math.Atan2(-math.Cos(r), math.Sin(r))
}

func quakeToEsker(v geometry.Vec3) geometry.Vec3 {
	return geometry.Vec3{
		X: v.X / quakeScale,
		Y: v.Z / quakeScale,
		Z: -v.Y / quakeScale,
	}
}
