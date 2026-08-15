package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.meech.cloud/ameech/esker/esk"
	"forge.meech.cloud/ameech/esker/gamedir"
)

func bootDemoFor(t *testing.T) (esk.Kernel, *Host) {
	t.Helper()

	k, h := hostWithTuning(t)
	dir, err := gamedir.Open(filepath.Join("..", gamedir.Default))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range dir.BootScripts() {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := k.Boot(string(src)); err != nil {
			t.Fatal(err)
		}
	}
	run(t, k, h, 150)
	return k, h
}

func handlerState(t *testing.T, k esk.Kernel, h *Host) string {
	t.Helper()
	stop := loop(t, k, h)
	v, err := k.Run("(tick-handlers)")
	stop()
	if err != nil {
		t.Fatalf("tick-handlers: %v", err)
	}
	return v.String()
}

// When the grunts finally kill you, the AI must not fall over. A monster holding
// your handle keeps chasing it, and a despawned handle is not nil — it is a
// number that no longer resolves.
func TestPlayerDeathDoesNotBreakTheAI(t *testing.T) {
	k, h := bootDemoFor(t)

	player := h.resolve(h.tags["player"])
	if player == nil {
		t.Fatal("no player to kill")
	}
	// Put a monster into the state the bug needs: chasing, holding the player's
	// handle. Waiting for one to find the player across the map is slower and
	// less reliable than saying so.
	stop := loop(t, k, h)
	if _, err := k.Run(`
		(define m (car (cdr (entities))))
		(entity-set! m 'target (find-tagged 'player))
		(entity-set! m 'state 'chase)
	`); err != nil {
		stop()
		t.Fatalf("setup: %v", err)
	}
	stop()

	run(t, k, h, 5)

	chasing := 0
	for _, e := range h.entities {
		if e.alive && e.props["state"].Str == "chase" {
			chasing++
		}
	}
	if chasing == 0 {
		t.Fatal("no monster is chasing; the test would not reach the bug")
	}
	t.Logf("%d monsters chasing", chasing)

	doomed := player.handle

	stop = loop(t, k, h)
	_, err := k.Run(`(damage (find-tagged 'player) 1000)`)
	stop()
	if err != nil {
		t.Fatalf("damage: %v", err)
	}

	run(t, k, h, 1)
	if h.resolve(doomed) != nil {
		t.Fatal("the player survived a thousand points of damage; the test proves nothing")
	}

	// The monster is still holding the dead handle here. Every frame it spends
	// in chase is a chance to raise "entity no longer exists" out of a builtin,
	// and three of those quarantine the handler that runs all the AI.
	run(t, k, h, 120)

	if s := handlerState(t, k, h); strings.Contains(s, "disabled") {
		t.Errorf("a tick handler quarantined itself after the player died: %s", s)
	}
}

// Dying has to be survivable: the camera follows the player entity, so without a
// respawn the view is stuck wherever you fell.
func TestPlayerRespawnsAfterDeath(t *testing.T) {
	k, h := bootDemoFor(t)

	before := h.resolve(h.tags["player"])
	if before == nil {
		t.Fatal("no player to kill")
	}
	doomed := before.handle

	stop := loop(t, k, h)
	if _, err := k.Run(`(damage (find-tagged 'player) 1000)`); err != nil {
		stop()
		t.Fatalf("damage: %v", err)
	}
	stop()

	run(t, k, h, 5)

	after, ok := h.Tagged("player")
	if !ok {
		t.Fatal("no player after death; the camera has nothing to follow")
	}
	if h.tags["player"] == doomed {
		t.Error("the player tag still points at the dead handle")
	}
	if d := after.Position.Sub(h.Level().PlayerStart).Length(); d > 5 {
		t.Errorf("respawned %.1f m from the player start", d)
	}
}

// Jumping should name a sound. The engine queues it and the game loop drains it
// — this asserts the script end, which is where the decision belongs.
func TestJumpingQueuesASound(t *testing.T) {
	k, h := bootDemoFor(t)

	player := h.resolve(h.tags["player"])
	if player == nil {
		t.Fatal("no player")
	}
	if !player.grounded {
		t.Fatal("the player is not grounded, so it cannot jump")
	}

	h.Sounds() // drain anything already queued

	const dt = 1.0 / 60.0
	effects, err := k.Tick(&esk.Facts{DT: dt, Frame: 999, Input: esk.InputState{Jump: true}})
	if err != nil {
		t.Fatal(err)
	}
	h.ApplyEffects(effects, dt)

	var heard []string
	heard = append(heard, h.Sounds()...)

	found := false
	for _, clip := range heard {
		if clip == "jump" {
			found = true
		}
	}
	if !found {
		t.Errorf("jumping queued %v, wanted a \"jump\" among them", heard)
	}
}

// Not jumping should stay quiet, or the sound fires every frame you stand still.
func TestStandingStillQueuesNoJumpSound(t *testing.T) {
	k, h := bootDemoFor(t)
	h.Sounds()

	const dt = 1.0 / 60.0
	for i := range 10 {
		effects, err := k.Tick(&esk.Facts{DT: dt, Frame: uint64(1000 + i)})
		if err != nil {
			t.Fatal(err)
		}
		h.ApplyEffects(effects, dt)
	}

	for _, clip := range h.Sounds() {
		if clip == "jump" {
			t.Error("a jump sound fired without the jump key")
		}
	}
}
