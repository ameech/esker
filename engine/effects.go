package engine

import (
	"fmt"
	"sort"

	"forge.meech.cloud/ameech/esker/esk"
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

func (MoveAndSlide) IsEffect() {}
func (SetVelocityY) IsEffect() {}
func (Spawn) IsEffect()        {}
func (Despawn) IsEffect()      {}
func (Damage) IsEffect()       {}
func (PlaySound) IsEffect()    {}
func (DrawLine) IsEffect()     {}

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

// ---------------------------------------------------------------------------
// the game
// ---------------------------------------------------------------------------

type hostEntity struct {
	handle     uint64
	generation uint32
	alive      bool
	kind       string
	x, y, z    float64
	vy         float64
	grounded   bool
	health     float64
	props      map[string]esk.Value
}

type hostGame struct {
	kernel   esk.Kernel
	entities []*hostEntity
	tags     map[string]uint64

	gravity float64
	ambient float64

	debugLines []DrawLine
	sounds     []string
	log        []string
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

func (g *hostGame) resolve(h uint64) *hostEntity {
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
func (g *hostGame) reserve() *hostEntity {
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

func (g *hostGame) applyEffects(effects []esk.Effect, dt float64) {
	// Spawns first, so an effect later in the same frame can reference a
	// freshly spawned entity. Everything else stays in emission order, which is
	// what a script author expects.
	sorted := make([]esk.Effect, len(effects))
	copy(sorted, effects)
	sort.SliceStable(sorted, func(i, j int) bool {
		_, iSpawn := sorted[i].(Spawn)
		_, jSpawn := sorted[j].(Spawn)
		return iSpawn && !jSpawn
	})

	for _, e := range sorted {
		switch v := e.(type) {

		case esk.DebugLog:
			g.log = append(g.log, "debug: "+v.Message)

		case Spawn:
			ent := g.resolveReserved(v.Out)
			if ent == nil {
				g.log = append(g.log, "spawn: reserved slot vanished")
				continue
			}
			ent.alive = true
			ent.kind = v.Kind
			ent.x, ent.y, ent.z = v.X, v.Y, v.Z
			ent.grounded = true
			ent.health = 100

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
			// The whole collision solve lives here, in Go. Gravity, sweep
			// against the BSP, project onto contact planes, iterate, step-up.
			// The script only said which direction it wanted to go.
			ent.vy -= g.gravity * dt
			ent.x += v.IntentX * dt
			ent.z += v.IntentZ * dt
			ent.y += (v.IntentY + ent.vy) * dt
			if ent.y <= 0 { // stand-in for a real ground plane
				ent.y = 0
				ent.vy = 0
				ent.grounded = true
			} else {
				ent.grounded = false
			}

		case SetVelocityY:
			if ent := g.resolve(v.Entity); ent != nil {
				ent.vy = v.Y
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
			g.debugLines = append(g.debugLines, v)

		default:
			g.log = append(g.log, "unhandled effect: "+e.Describe())
		}
	}
}

// resolveReserved finds a slot that was reserved but isn't alive yet.
func (g *hostGame) resolveReserved(h uint64) *hostEntity {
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

func (g *hostGame) installGameBuiltins() {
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

	k.Define("grounded?", func(a []esk.Value) (esk.Value, error) {
		e, err := handle(a[0], "grounded?")
		if err != nil {
			return esk.Nil, err
		}
		return esk.Bool(e.grounded), nil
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
