package game

import (
	"fmt"
	"math"
	"sort"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/parsing"
	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/engine/texture"
	"forge.meech.cloud/ameech/esker/esk"
	"forge.meech.cloud/ameech/esker/gamedir"
)

// This file is the HOST side of the esk seam: the game's own effect types, the
// loop that applies them, and the builtins that emit them. Nothing in esk knows
// these types exist — Effect is just a marker interface, so they live here,
// next to the builtins that create them.

// ---------------------------------------------------------------------------
// the game's own effect types
// ---------------------------------------------------------------------------
//
// Pure data. No back-pointer to the game, no Execute method. That's what makes
// them loggable, replayable, and safe to discard wholesale when a script errors
// halfway through a frame.

type MoveAndSlide struct {
	Entity  uint64
	IntentX float64
	IntentY float64
	IntentZ float64
}

type SetVelocityY struct {
	Entity uint64
	Y      float64
}

type Spawn struct {
	Kind    string
	X, Y, Z float64
	Out     uint64 // handle reserved synchronously at emit time
}

type Despawn struct{ Entity uint64 }

type Damage struct {
	Entity uint64
	Amount float64
}

type PlaySound struct {
	Clip    string
	X, Y, Z float64
}

type DrawLine struct {
	X1, Y1, Z1 float64
	X2, Y2, Z2 float64
}

// LoadMap replaces the world. It is an effect rather than something load-map
// does immediately for the usual reason: the renderer walks the level, and
// swapping it out from under a half-finished frame would tear.
type LoadMap struct {
	Name string
}

func (MoveAndSlide) IsEffect() {}
func (SetVelocityY) IsEffect() {}
func (Spawn) IsEffect()        {}
func (Despawn) IsEffect()      {}
func (Damage) IsEffect()       {}
func (PlaySound) IsEffect()    {}
func (DrawLine) IsEffect()     {}
func (LoadMap) IsEffect()      {}

func (m MoveAndSlide) Describe() string {
	return fmt.Sprintf("(move-and-slide %d %g %g %g)", m.Entity, m.IntentX, m.IntentY, m.IntentZ)
}
func (s SetVelocityY) Describe() string { return fmt.Sprintf("(set-velocity-y %d %g)", s.Entity, s.Y) }
func (s Spawn) Describe() string {
	return fmt.Sprintf("(spawn %s %g %g %g) -> %d", s.Kind, s.X, s.Y, s.Z, s.Out)
}
func (d Despawn) Describe() string   { return fmt.Sprintf("(despawn %d)", d.Entity) }
func (d Damage) Describe() string    { return fmt.Sprintf("(damage %d %g)", d.Entity, d.Amount) }
func (p PlaySound) Describe() string { return fmt.Sprintf("(play-sound %s)", p.Clip) }
func (DrawLine) Describe() string    { return "(draw-line ...)" }
func (l LoadMap) Describe() string   { return fmt.Sprintf("(load-map %q)", l.Name) }

// ---------------------------------------------------------------------------
// the game
// ---------------------------------------------------------------------------

type hostEntity struct {
	handle     uint64
	generation uint32
	alive      bool
	kind       string
	x, y, z    float64
	velocity   geometry.Vec3 // m/s, world space; carried between frames
	wish       geometry.Vec3 // this frame's requested velocity, world space
	wishY      float64       // vertical intent, added on top of gravity
	yaw        float64       // radians; move-and-slide intent is relative to this
	radius     float64
	grounded   bool
	health     float64
	props      map[string]esk.Value
}

// Host is the script-facing half of the game: the entities scripts can see, the
// builtins they call, and the loop that applies what they decided. The renderer
// and the Go-side Player are deliberately NOT in here — this is only the surface
// esk is allowed to touch.
type Host struct {
	kernel   esk.Kernel
	dir      *gamedir.Dir
	textures *texture.TextureCache
	entities []*hostEntity
	tags     map[string]uint64

	// level is allocated once and NEVER reassigned — loading a map overwrites
	// its contents in place. Tuning registers pointers into it ((tune 'gravity
	// ...) holds &level.Gravity), and the renderer holds the same pointer, so
	// swapping the struct would leave both aiming at a discarded level with no
	// error to notice.
	level *scene.Level

	// mapGeneration increments on every successful load, so the caller can tell
	// "the world changed" without diffing it — that is the cue to put the player
	// back at the spawn point.
	mapGeneration uint64

	// DebugLines holds this frame's (draw-line ...) output. Cleared at the top
	// of every ApplyEffects: debug drawing is per-frame, and a script that stops
	// emitting a line should see it disappear rather than have it stick.
	DebugLines []DrawLine

	sounds []string
	log    []string
}

// maxLog bounds the log ring. Without it a script logging once per frame grows
// the slice forever at 60 fps.
const maxLog = 256

// defaultEntityRadius is the collision radius a spawned entity gets. Matches the
// player until entity kinds carry their own extents.
const defaultEntityRadius = 0.5

// eyeHeight is where an entity looks from, for line-of-sight tests.
const eyeHeight = 1.5

// NewHost builds the host for a game directory. dir may be nil, which gives a
// host with no way to load maps — enough for tests and a bare kernel.
//
// The level starts empty rather than nil: an empty level has no colliders, so
// movement and rendering both work on frame one, before any script has said
// which map to load.
func NewHost(kernel esk.Kernel, dir *gamedir.Dir) *Host {
	h := &Host{
		kernel: kernel,
		dir:    dir,
		tags:   map[string]uint64{},
		level:  &scene.Level{Gravity: scene.DefaultGravity, Move: scene.DefaultMoveParams()},
	}
	if dir != nil {
		h.textures = texture.NewTextureCache(dir.Textures())
	}
	return h
}

// Level is the world, and the pointer is stable for the life of the host.
func (g *Host) Level() *scene.Level { return g.level }

// EntityView is what a renderer is allowed to know about an entity: where it is
// and how big, not the property map or the health. A value copy rather than a
// pointer, so drawing can't accidentally write back into the entity table.
type EntityView struct {
	Kind     string
	Position geometry.Vec3
	Yaw      float64
	Radius   float64
	Grounded bool
}

// Tagged looks up an entity by the tag a script gave it, which is how the game
// loop finds the player without knowing anything about entity handles.
func (g *Host) Tagged(tag string) (EntityView, bool) {
	e := g.resolve(g.tags[tag])
	if e == nil {
		return EntityView{}, false
	}
	return EntityView{
		Kind:     e.kind,
		Position: geometry.Vec3{X: e.x, Y: e.y, Z: e.z},
		Yaw:      e.yaw,
		Radius:   e.radius,
		Grounded: e.grounded,
	}, true
}

// EntityViews snapshots the live entities. Allocating a slice per frame is
// wasteful and deliberate for now: the alternative is handing out the entity
// pointers, and the whole point of the effect discipline is that nothing
// outside this file writes to them.
func (g *Host) EntityViews() []EntityView {
	out := make([]EntityView, 0, len(g.entities))
	for _, e := range g.entities {
		if !e.alive {
			continue
		}
		out = append(out, EntityView{
			Kind:     e.kind,
			Position: geometry.Vec3{X: e.x, Y: e.y, Z: e.z},
			Yaw:      e.yaw,
			Radius:   e.radius,
			Grounded: e.grounded,
		})
	}
	return out
}

// MapGeneration increments each time a map finishes loading.
func (g *Host) MapGeneration() uint64 { return g.mapGeneration }

// Sounds returns the clips queued since the last call and clears the queue.
// Nothing plays audio yet; this is the seam where a mixer would read from.
func (g *Host) Sounds() []string {
	out := g.sounds
	g.sounds = nil
	return out
}

// Log returns the accumulated script-visible log lines.
func (g *Host) Log() []string { return g.log }

func (g *Host) logf(format string, args ...any) {
	if len(g.log) >= maxLog {
		g.log = append(g.log[:0], g.log[1:]...)
	}
	g.log = append(g.log, fmt.Sprintf(format, args...))
}

// Handles pack an index and a generation. Despawn bumps the generation, so a
// stale handle held by a script resolves to a clean error instead of silently
// aliasing whatever got spawned into that slot.
func makeHandle(index int, gen uint32) uint64 {
	return uint64(index)<<32 | uint64(gen)
}

func splitHandle(h uint64) (int, uint32) {
	return int(h >> 32), uint32(h & 0xffffffff)
}

func (g *Host) resolve(h uint64) *hostEntity {
	i, gen := splitHandle(h)
	if i < 0 || i >= len(g.entities) {
		return nil
	}
	e := g.entities[i]
	if !e.alive || e.generation != gen {
		return nil
	}
	return e
}

// reserve allocates a slot and marks it live immediately, so spawn can return a
// handle a script can use in the same frame — (entity-set! e ...) right after
// (spawn ...) has to work.
//
// Allocating an index isn't a mutation the renderer can observe: the render
// pass runs after applyEffects, so it never sees the half-initialised state.
// Actually MOVING something is different, which is why that stays an effect.
func (g *Host) reserve() *hostEntity {
	for i, e := range g.entities {
		if !e.alive {
			e.generation++
			e.handle = makeHandle(i, e.generation)
			e.props = map[string]esk.Value{}
			e.alive = true // live from this instant, so the handle works NOW
			return e
		}
	}
	e := &hostEntity{handle: makeHandle(len(g.entities), 0), props: map[string]esk.Value{}, alive: true}
	g.entities = append(g.entities, e)
	return e
}

// ---------------------------------------------------------------------------
// THE APPLY LOOP — this is what goes in the `for _, effect := range effects` body
// ---------------------------------------------------------------------------

// ApplyEffects is the ONLY place scripts mutate engine state. Call it once per
// frame with what Tick returned, before the simulation that reads the result.
// applyRank orders effects within a frame. Lower runs first.
func applyRank(e esk.Effect) int {
	switch e.(type) {
	case LoadMap:
		return 0
	case Spawn:
		return 1
	default:
		return 2
	}
}

func (g *Host) ApplyEffects(effects []esk.Effect, dt float64) {
	// Debug lines are per-frame, so last frame's go now rather than
	// accumulating for the life of the process.
	g.DebugLines = g.DebugLines[:0]

	// Order: the map, then spawns, then everything else in emission order.
	//
	// The map goes first because scene.lisp reads (load-map ...) then (spawn ...)
	// in one breath and means them in that order. Spawns go before the rest so an
	// effect later in the same frame can reference a freshly spawned entity.
	// Everything after that stays in the order the script emitted it, which is
	// what an author expects.
	sorted := make([]esk.Effect, len(effects))
	copy(sorted, effects)
	sort.SliceStable(sorted, func(i, j int) bool {
		return applyRank(sorted[i]) < applyRank(sorted[j])
	})

	for _, e := range sorted {
		switch v := e.(type) {

		case esk.DebugLog:
			g.logf("debug: %s", v.Message)

		case LoadMap:
			if err := g.loadMap(v.Name); err != nil {
				g.logf("load-map: %v", err)
			}

		case Spawn:
			ent := g.resolveReserved(v.Out)
			if ent == nil {
				g.logf("spawn: reserved slot vanished")
				continue
			}
			ent.alive = true
			ent.kind = v.Kind
			ent.x, ent.y, ent.z = v.X, v.Y, v.Z
			ent.radius = defaultEntityRadius
			ent.health = 100

			// NOT grounded. Something spawned in mid-air is falling, and the
			// first Settle is what decides otherwise. Claiming it is grounded
			// buys one frame of step-up and costs a frame of full ground
			// acceleration applied to a thing in free fall.
			ent.grounded = false
			ent.velocity = geometry.Vec3{}

		case Despawn:
			if ent := g.resolve(v.Entity); ent != nil {
				ent.alive = false
				ent.generation++ // invalidates every outstanding handle
			}

		case MoveAndSlide:
			ent := g.resolve(v.Entity)
			if ent == nil {
				continue // stale handle: skip, don't crash
			}
			// Record the wish; the physics pass below does the moving. Emitting
			// this twice in a frame sets the wish twice rather than moving
			// twice, which is the more forgiving reading of two scripts both
			// trying to drive the same entity.
			//
			// Intent is entity-LOCAL: -Z is forward, +X is right, and the engine
			// rotates it by the entity's yaw. That is why (face-toward ...) then
			// "walk forward" is all a script has to say — it never does its own
			// trigonometry.
			ent.wish = geometry.RotationY(ent.yaw).
				MulVec4(geometry.Vec3{X: v.IntentX, Z: v.IntentZ}.Dir()).
				Vec3Dir()
			ent.wishY = v.IntentY

		case SetVelocityY:
			if ent := g.resolve(v.Entity); ent != nil {
				ent.velocity.Y = v.Y
				ent.grounded = false
			}

		case Damage:
			if ent := g.resolve(v.Entity); ent != nil {
				ent.health -= v.Amount
				if ent.health <= 0 {
					ent.alive = false
					ent.generation++
				}
			}

		case PlaySound:
			g.sounds = append(g.sounds, v.Clip)

		case DrawLine:
			g.DebugLines = append(g.DebugLines, v)

		default:
			g.logf("unhandled effect: %s", e.Describe())
		}
	}

	// Physics runs for EVERY entity, every frame, whether or not a script asked
	// it to move. Gravity is not a decision a script gets to make: an idle
	// monster that never emits move-and-slide still has to fall, and before this
	// ran unconditionally, a map's worth of monsters hung motionless in the air
	// wherever they were spawned.
	for _, ent := range g.entities {
		if ent.alive {
			g.integrate(ent, dt)
		}
	}
}

// integrate advances one entity by dt: gravity, friction, acceleration toward
// whatever it wished for this frame, then the collision solve.
func (g *Host) integrate(ent *hostEntity, dt float64) {
	ent.velocity.Y -= g.level.Gravity * dt

	// The wish's LENGTH is the speed to accelerate toward; its direction is
	// where. A zero-length wish means "no input", which is different from
	// "stop" — friction does the stopping.
	wishSpeed := math.Hypot(ent.wish.X, ent.wish.Z)
	var wishDir geometry.Vec3
	if wishSpeed > 0 {
		wishDir = geometry.Vec3{X: ent.wish.X / wishSpeed, Z: ent.wish.Z / wishSpeed}
	}

	// Friction before acceleration, as Quake does it: otherwise this frame's
	// input is immediately eaten by this frame's friction.
	move := g.level.Move
	ent.velocity = scene.ApplyFriction(ent.velocity, ent.grounded, dt, move)
	if ent.grounded {
		ent.velocity = scene.Accelerate(ent.velocity, wishDir, wishSpeed, move.GroundAccel, dt)
	} else {
		ent.velocity = scene.AirAccelerate(ent.velocity, wishDir, wishSpeed, dt, move)
	}

	pos := geometry.Vec3{X: ent.x, Y: ent.y, Z: ent.z}

	// Horizontal and vertical resolve separately, so walking into a wall doesn't
	// also cancel the fall (and vice versa). scene.Slide carries the step-up,
	// which is what lets anything using this — the player included — walk up
	// stairs.
	pos = scene.Slide(g.level, pos,
		geometry.Vec3{X: ent.velocity.X * dt, Z: ent.velocity.Z * dt},
		ent.radius, ent.grounded)

	pos, hitFloor := scene.Settle(g.level, pos, (ent.wishY+ent.velocity.Y)*dt, ent.radius)
	if hitFloor {
		ent.velocity.Y = 0
	}

	// Grounded is a probe, not a memory of this frame's collision. See
	// scene.OnGround: keying friction off "did I collide" makes a slope feel
	// like ice, because you only actually penetrate it every few frames.
	ent.grounded = scene.OnGround(g.level, pos, ent.velocity, ent.radius)
	ent.x, ent.y, ent.z = pos.X, pos.Y, pos.Z

	// The wish lasts one frame. A script that stops asking to move stops moving
	// — under friction, not instantly.
	ent.wish = geometry.Vec3{}
	ent.wishY = 0
}

// resolvePos pushes a position back out of level geometry, discarding the
// grounded report. An empty level has no colliders, so this is a no-op until a
// map is loaded.
func (g *Host) resolvePos(pos geometry.Vec3, radius float64) geometry.Vec3 {
	out, _, _ := g.level.Resolve(pos, radius)
	return out
}

func (g *Host) resolveGround(pos geometry.Vec3, radius float64) (geometry.Vec3, bool) {
	out, grounded, _ := g.level.Resolve(pos, radius)
	return out, grounded
}

// loadMap parses a map and installs it, IN PLACE. Reassigning g.level would
// invalidate every pointer handed out — the renderer's, and every tunable
// registered as &level.Field — so the contents are overwritten and the tunables
// that outlive a map (gravity) are carried across.
//
// The file IO happens inside the frame. That is a visible hitch on a big map,
// and acceptable for a dev-loop feature; a real loader would do this off-thread
// and swap when it finished.
func (g *Host) loadMap(name string) error {
	if g.dir == nil {
		return fmt.Errorf("no game directory: nothing to load %q from", name)
	}

	path, err := g.dir.Map(name)
	if err != nil {
		return err
	}
	parsed, err := parsing.ParseMapFile(path)
	if err != nil {
		return err
	}
	loaded, err := scene.LevelFromMap(parsed, g.textures)
	if err != nil {
		return err
	}

	// These survive the swap: they are tuned, not authored, and losing what you
	// just dialled in every time you reload a map is miserable.
	gravity, move := g.level.Gravity, g.level.Move

	*g.level = *loaded
	g.level.Gravity = gravity
	g.level.Move = move
	g.mapGeneration++

	g.logf("loaded map %s (%d nodes)", name, len(g.level.Nodes))
	return nil
}

// resolveReserved finds a slot that was reserved but isn't alive yet.
func (g *Host) resolveReserved(h uint64) *hostEntity {
	i, gen := splitHandle(h)
	if i < 0 || i >= len(g.entities) {
		return nil
	}
	if e := g.entities[i]; e.generation == gen {
		return e
	}
	return nil
}

// ---------------------------------------------------------------------------
// builtins — the seam. Queries return immediately; mutations emit effects.
// ---------------------------------------------------------------------------

// InstallBuiltins registers the game vocabulary with the kernel. Call it before
// Boot, so scripts loaded at startup can already see these names.
func (g *Host) InstallBuiltins() {
	k := g.kernel

	handle := func(v esk.Value, what string) (*hostEntity, error) {
		if v.Kind != esk.KindNumber {
			return nil, fmt.Errorf("%s: want an entity handle, got %s", what, v.TypeName())
		}
		e := g.resolve(uint64(v.Num))
		if e == nil {
			return nil, fmt.Errorf("%s: entity %d no longer exists", what, uint64(v.Num))
		}
		return e, nil
	}

	// --- mutations: emit effects ---

	// (load-map "jrbase1.map") — resolved against the game directory's maps/,
	// so a script can never name a path outside the game it belongs to.
	k.Define("load-map", func(a []esk.Value) (esk.Value, error) {
		if len(a) != 1 {
			return esk.Nil, fmt.Errorf("want (load-map \"name.map\")")
		}
		name, ok := a[0].AsString()
		if !ok {
			return esk.Nil, fmt.Errorf("want a map name as a string, got %s", a[0].TypeName())
		}
		// Resolve now, so a typo is an error at the prompt rather than a log
		// line one frame later that nobody is looking at.
		if g.dir != nil {
			if _, err := g.dir.Map(name); err != nil {
				return esk.Nil, err
			}
		}
		k.Emit(LoadMap{Name: name})
		return esk.Nil, nil
	})

	k.Define("move-and-slide", func(a []esk.Value) (esk.Value, error) {
		if len(a) != 4 {
			return esk.Nil, fmt.Errorf("want (move-and-slide self x y z)")
		}
		if _, err := handle(a[0], "move-and-slide"); err != nil {
			return esk.Nil, err
		}
		k.Emit(MoveAndSlide{uint64(a[0].Num), a[1].Num, a[2].Num, a[3].Num})
		return esk.Nil, nil
	})

	k.Define("set-velocity-y", func(a []esk.Value) (esk.Value, error) {
		if _, err := handle(a[0], "set-velocity-y"); err != nil {
			return esk.Nil, err
		}
		k.Emit(SetVelocityY{uint64(a[0].Num), a[1].Num})
		return esk.Nil, nil
	})

	// spawn reserves the slot NOW and returns the handle synchronously, so a
	// script can reference the new entity in the same frame it created it.
	k.Define("spawn", func(a []esk.Value) (esk.Value, error) {
		if len(a) != 4 {
			return esk.Nil, fmt.Errorf("want (spawn kind x y z)")
		}
		ent := g.reserve()
		k.Emit(Spawn{a[0].Str, a[1].Num, a[2].Num, a[3].Num, ent.handle})
		return esk.Number(float64(ent.handle)), nil
	})

	// spawn-tagged is spawn plus a name other entities can find it by. Storing
	// the handle in a script global instead would go stale on reload and would
	// survive a despawn; the tag is resolved against the live table every time.
	k.Define("spawn-tagged", func(a []esk.Value) (esk.Value, error) {
		if len(a) != 5 {
			return esk.Nil, fmt.Errorf("want (spawn-tagged 'tag kind x y z)")
		}
		if a[0].Kind != esk.KindSymbol {
			return esk.Nil, fmt.Errorf("want a quoted symbol like (spawn-tagged 'player ...)")
		}
		ent := g.reserve()
		g.tags[a[0].Str] = ent.handle
		k.Emit(Spawn{a[1].Str, a[2].Num, a[3].Num, a[4].Num, ent.handle})
		return esk.Number(float64(ent.handle)), nil
	})

	k.Define("find-tagged", func(a []esk.Value) (esk.Value, error) {
		if len(a) != 1 || a[0].Kind != esk.KindSymbol {
			return esk.Nil, fmt.Errorf("want (find-tagged 'tag)")
		}
		h, ok := g.tags[a[0].Str]
		if !ok || g.resolve(h) == nil {
			return esk.Nil, nil // absent and dead are the same answer to a script
		}
		return esk.Number(float64(h)), nil
	})

	k.Define("despawn", func(a []esk.Value) (esk.Value, error) {
		if _, err := handle(a[0], "despawn"); err != nil {
			return esk.Nil, err
		}
		k.Emit(Despawn{uint64(a[0].Num)})
		return esk.Nil, nil
	})

	k.Define("damage", func(a []esk.Value) (esk.Value, error) {
		if _, err := handle(a[0], "damage"); err != nil {
			return esk.Nil, err
		}
		k.Emit(Damage{uint64(a[0].Num), a[1].Num})
		return esk.Nil, nil
	})

	k.Define("play-sound", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "play-sound")
		if err != nil {
			return esk.Nil, err
		}
		k.Emit(PlaySound{a[1].Str, e.x, e.y, e.z})
		return esk.Nil, nil
	})

	k.Define("draw-line", func(a []esk.Value) (esk.Value, error) {
		if len(a) != 6 {
			return esk.Nil, fmt.Errorf("want (draw-line x1 y1 z1 x2 y2 z2)")
		}
		k.Emit(DrawLine{a[0].Num, a[1].Num, a[2].Num, a[3].Num, a[4].Num, a[5].Num})
		return esk.Nil, nil
	})

	// face-toward is a mutation, but of the entity's own facing rather than of
	// anything the renderer walks mid-frame, so it applies directly for the same
	// reason entity-set! does.
	k.Define("face-toward", func(a []esk.Value) (esk.Value, error) {
		self, err := handle(a[0], "face-toward")
		if err != nil {
			return esk.Nil, err
		}
		target, err := handle(a[1], "face-toward")
		if err != nil {
			return esk.Nil, err
		}
		// RotationY(yaw) maps forward (0,0,-1) to (-sin, 0, -cos), so aiming at a
		// delta (dx, dz) means sin = -dx and cos = -dz. Both terms are negated;
		// negating only one mirrors the heading about that axis, which looks like
		// a monster walking into the wall behind it.
		self.yaw = math.Atan2(-(target.x - self.x), -(target.z - self.z))
		return esk.Nil, nil
	})

	// set-yaw points an entity directly, for a mover whose facing comes from
	// somewhere other than its target — the player, whose yaw is the mouse.
	k.Define("set-yaw", func(a []esk.Value) (esk.Value, error) {
		self, err := handle(a[0], "set-yaw")
		if err != nil {
			return esk.Nil, err
		}
		if len(a) != 2 || a[1].Kind != esk.KindNumber {
			return esk.Nil, fmt.Errorf("want (set-yaw self radians)")
		}
		self.yaw = a[1].Num
		return esk.Nil, nil
	})

	// --- queries: return immediately, no effect ---
	//
	// These answer a question rather than changing anything, so deferring them
	// would be pointless. A script needs the answer NOW to decide what to do.

	k.Define("pos-x", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "pos-x")
		if err != nil {
			return esk.Nil, err
		}
		return esk.Number(e.x), nil
	})
	k.Define("pos-y", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "pos-y")
		if err != nil {
			return esk.Nil, err
		}
		return esk.Number(e.y), nil
	})
	k.Define("pos-z", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "pos-z")
		if err != nil {
			return esk.Nil, err
		}
		return esk.Number(e.z), nil
	})

	// can-see? is the AI's eyes: a straight line from one entity to the other,
	// tested against level geometry. Both ends are raised to eye height, because
	// a segment starting at floor level begins inside the floor brush and would
	// report "blocked" from anywhere.
	k.Define("can-see?", func(a []esk.Value) (esk.Value, error) {
		self, err := handle(a[0], "can-see?")
		if err != nil {
			return esk.Nil, err
		}
		target, err := handle(a[1], "can-see?")
		if err != nil {
			return esk.Nil, err
		}
		from := geometry.Vec3{X: self.x, Y: self.y + eyeHeight, Z: self.z}
		to := geometry.Vec3{X: target.x, Y: target.y + eyeHeight, Z: target.z}
		return esk.Bool(!g.level.SegmentBlocked(from, to)), nil
	})

	// player-start is the map's info_player_start. Only meaningful once a map
	// has been applied — see the note in scene.lisp about why spawning waits for
	// a frame.
	k.Define("player-start", func(a []esk.Value) (esk.Value, error) {
		p := g.level.PlayerStart
		return esk.List([]esk.Value{
			esk.Number(p.X), esk.Number(p.Y), esk.Number(p.Z),
		}), nil
	})

	// map-entities returns where the level designer put things:
	//
	//   (map-entities 'monster_army) => (((x y z) yaw) ...)
	//
	// The engine has no idea what a monster_army is — it passes the classname
	// through verbatim, and the script decides what to spawn for it. That is why
	// placing a new kind of monster never needs a Go change.
	k.Define("map-entities", func(a []esk.Value) (esk.Value, error) {
		if len(a) != 1 {
			return esk.Nil, fmt.Errorf("want (map-entities 'classname)")
		}
		class := a[0].Str
		if class == "" {
			return esk.Nil, fmt.Errorf("want a classname, got %s", a[0].TypeName())
		}

		out := []esk.Value{}
		for _, e := range g.level.Entities {
			if e.Classname != class {
				continue
			}
			out = append(out, esk.List([]esk.Value{
				esk.Number(e.Origin.X),
				esk.Number(e.Origin.Y),
				esk.Number(e.Origin.Z),
				esk.Number(e.Yaw),
			}))
		}
		return esk.List(out), nil
	})

	// map-loaded? lets a script tell "no map yet" from "a map at the origin".
	k.Define("map-loaded?", func(a []esk.Value) (esk.Value, error) {
		return esk.Bool(g.mapGeneration > 0), nil
	})

	k.Define("yaw", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "yaw")
		if err != nil {
			return esk.Nil, err
		}
		return esk.Number(e.yaw), nil
	})

	k.Define("grounded?", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "grounded?")
		if err != nil {
			return esk.Nil, err
		}
		return esk.Bool(e.grounded), nil
	})

	// set-health writes the health that damage actually decrements.
	//
	// Without this a script can only reach the property map, and
	// (entity-set! e 'health 40) looks like it sets an entity's health while
	// changing nothing the engine reads — the entity still dies at the default.
	// Two fields called health, one of them decorative, is a trap.
	k.Define("set-health", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "set-health")
		if err != nil {
			return esk.Nil, err
		}
		if len(a) != 2 || a[1].Kind != esk.KindNumber {
			return esk.Nil, fmt.Errorf("want (set-health self amount)")
		}
		e.health = a[1].Num
		return esk.Nil, nil
	})

	k.Define("health", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "health")
		if err != nil {
			return esk.Nil, err
		}
		return esk.Number(e.health), nil
	})

	k.Define("alive?", func(a []esk.Value) (esk.Value, error) {
		if a[0].Kind != esk.KindNumber {
			return esk.False, nil
		}
		return esk.Bool(g.resolve(uint64(a[0].Num)) != nil), nil
	})

	k.Define("entities", func(a []esk.Value) (esk.Value, error) {
		out := []esk.Value{}
		for _, e := range g.entities {
			if e.alive {
				out = append(out, esk.Number(float64(e.handle)))
			}
		}
		return esk.List(out), nil
	})

	// Property storage: script-owned, so a direct write can't corrupt anything
	// the engine reads mid-frame. Engine state goes through effects; behavior
	// state does not.
	k.Define("entity-get", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "entity-get")
		if err != nil {
			return esk.Nil, err
		}
		return e.props[a[1].Str], nil
	})

	k.Define("entity-set!", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "entity-set!")
		if err != nil {
			return esk.Nil, err
		}
		e.props[a[1].Str] = a[2]
		return esk.Nil, nil
	})
}
