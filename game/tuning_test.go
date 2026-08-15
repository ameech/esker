package game

import (
	"path/filepath"
	"testing"

	"forge.meech.cloud/ameech/esker/esk"
	"forge.meech.cloud/ameech/esker/gamedir"
)

// hostWithTuning mirrors what cmd/esker does: register pointers into the live
// level BEFORE booting scripts, so a (tune ...) at the top of tuning.lisp lands.
func hostWithTuning(t *testing.T) (esk.Kernel, *Host) {
	t.Helper()

	dir, err := gamedir.Open(filepath.Join("..", gamedir.Default))
	if err != nil {
		t.Fatal(err)
	}

	k := esk.NewKernel()
	h := NewHost(k, dir)
	h.InstallBuiltins()

	// The renderer's tunables belong to cmd/esker, which isn't here; they get
	// scratch variables so that a game dir tuning them still boots.
	var fov, ambient float64
	var showEntities bool

	level := h.Level()
	k.SetTuning(esk.NewTuning().
		Float("gravity", &level.Gravity).
		Float("friction", &level.Move.Friction).
		Float("stop-speed", &level.Move.StopSpeed).
		Float("ground-accel", &level.Move.GroundAccel).
		Float("air-accel", &level.Move.AirAccel).
		Float("air-cap", &level.Move.AirWishSpeedCap).
		Float("fov", &fov).
		Float("ambient", &ambient).
		Bool("show-entities", &showEntities))

	return k, h
}

func TestTuneWorksAtBootTime(t *testing.T) {
	k, h := hostWithTuning(t)

	if _, err := k.Boot(`(tune 'friction 6)`); err != nil {
		t.Fatalf("tune at boot: %v", err)
	}
	if got := h.Level().Move.Friction; got != 6 {
		t.Errorf("friction = %v, want 6", got)
	}
}

// The level is overwritten in place on a map load, and tuned values are copied
// across deliberately. Without that, everything you dialled in would silently
// revert the moment scene.lisp loaded its map — which happens one frame AFTER
// tuning.lisp ran.
func TestTunedValuesSurviveAMapLoad(t *testing.T) {
	k, h := hostWithTuning(t)

	if _, err := k.Boot(`
		(tune 'friction 6)
		(tune 'gravity 40)
		(tune 'air-cap 2)
		(load-map "jrbase1.map")
	`); err != nil {
		t.Fatalf("boot: %v", err)
	}

	run(t, k, h, 2) // the map load is an effect; it lands on the next tick

	if h.MapGeneration() == 0 {
		t.Fatal("the map never loaded; the test proves nothing")
	}

	level := h.Level()
	if level.Move.Friction != 6 {
		t.Errorf("friction = %v after a map load, want 6", level.Move.Friction)
	}
	if level.Gravity != 40 {
		t.Errorf("gravity = %v after a map load, want 40", level.Gravity)
	}
	if level.Move.AirWishSpeedCap != 2 {
		t.Errorf("air-cap = %v after a map load, want 2", level.Move.AirWishSpeedCap)
	}
}

// A typo should be an error at the prompt, not a silent no-op. That is the whole
// reason tunables are registered up front.
func TestTuningATypoIsAnError(t *testing.T) {
	k, _ := hostWithTuning(t)

	if _, err := k.Boot(`(tune 'frction 6)`); err == nil {
		t.Error("a misspelled tunable was accepted silently")
	}
}
