package game

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.meech.cloud/ameech/esker/engine/geometry"
	"forge.meech.cloud/ameech/esker/engine/scene"
	"forge.meech.cloud/ameech/esker/esk"
	"forge.meech.cloud/ameech/esker/gamedir"
)

// The shipped game directory has to actually run. Booting the scripts is not
// enough to prove that: a body full of undefined symbols boots fine and only
// fails when something calls it, three frames before the handler quarantines
// itself. So this runs frames and then asserts nothing got quarantined.
func TestDemoGameDirectoryRuns(t *testing.T) {
	// With a tuning registry attached, as cmd/esker does. tuning.lisp calls
	// (tune ...), which errors without one — so booting without a registry
	// would fail here for a reason the real program never hits.
	k, h := hostWithTuning(t)

	dir, err := gamedir.Open(filepath.Join("..", gamedir.Default))
	if err != nil {
		t.Fatalf("the demo game directory should exist: %v", err)
	}

	scripts := dir.BootScripts()
	if len(scripts) != 3 {
		t.Fatalf("expected tuning/behavior/scene, got %v", scripts)
	}
	for _, path := range scripts {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := k.Boot(string(src)); err != nil {
			t.Fatalf("boot %s: %v", filepath.Base(path), err)
		}
	}

	const dt = 1.0 / 60.0
	for i := range 150 { // long enough for anything falling to land
		effects, err := k.Tick(&esk.Facts{DT: dt, Frame: uint64(i)})
		if err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
		h.ApplyEffects(effects, dt)
	}

	// A handler that keeps failing is disabled after three tries, and that is the
	// symptom of a script calling a builtin that does not exist. tick-handlers
	// marks the disabled ones, which is the only in-process way to see it —
	// the failure itself is only printed.
	stop := loop(t, k, h)
	handlers, err := k.Run("(tick-handlers)")
	stop()
	if err != nil {
		t.Fatalf("tick-handlers: %v", err)
	}
	if strings.Contains(handlers.String(), "disabled") {
		t.Errorf("a tick handler quarantined itself: %s", handlers)
	}

	for _, line := range h.Log() {
		if strings.Contains(line, "unhandled effect") {
			t.Errorf("host does not handle an effect its own builtins emit: %s", line)
		}
	}

	// The scene loaded a map, so the world is not empty.
	if h.MapGeneration() == 0 {
		t.Error("scene.lisp never loaded a map")
	}
	if len(h.Level().Nodes) == 0 {
		t.Error("the loaded map produced no geometry")
	}

	// One monster per placement in the map, plus the player.
	var placements []scene.MapEntity
	for _, e := range h.Level().Entities {
		if e.Classname == "monster_army" || e.Classname == "monster_dog" {
			placements = append(placements, e)
		}
	}
	if len(placements) == 0 {
		t.Fatal("jrbase1 declares no monsters; the placement checks prove nothing")
	}

	views := h.EntityViews()
	if len(views) != len(placements)+1 {
		t.Errorf("entity count = %d, want %d (player + %d placed monsters)",
			len(views), len(placements)+1, len(placements))
	}
	if h.resolve(h.tags["player"]) == nil {
		t.Error("the player is not findable by tag")
	}

	start := h.Level().PlayerStart
	if start == (geometry.Vec3{}) {
		t.Fatal("jrbase1 has no info_player_start")
	}
	if p, _ := h.Tagged("player"); p.Position.Sub(start).Length() > 5 {
		t.Errorf("the player spawned %.1f m from the player start", p.Position.Sub(start).Length())
	}

	// Every monster should still be HORIZONTALLY near where the designer put it.
	// Drifting sideways means it spawned inside geometry and got squeezed out,
	// which is the symptom of placements being read or converted wrongly.
	//
	// Vertical drift is not checked: not every brush entity is collidable yet
	// (func_door is commented out of LevelFromMap's allow-list), so a monster
	// placed on a lift or a door has nothing to stand on and falls to the floor
	// below. That is a level-geometry gap, not a placement bug.
	for _, e := range views {
		if e.Kind == "player" {
			continue
		}
		nearest := math.Inf(1)
		for _, p := range placements {
			d := e.Position.Sub(p.Origin)
			d.Y = 0
			nearest = math.Min(nearest, d.Length())
		}
		if nearest > 2 {
			t.Errorf("a %s ended up %.1f m horizontally from the nearest map placement, at %v",
				e.Kind, nearest, e.Position)
		}
	}

	// They must be standing on something, not hanging in the air. Physics runs
	// for every entity every frame — an idle monster that never emits
	// move-and-slide still falls — and this is what proves it.
	for _, e := range views {
		if !e.Grounded {
			t.Errorf("a %s at %v is not grounded after a second of simulation", e.Kind, e.Position)
		}
	}
}
