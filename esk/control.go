package esk

import "fmt"

// Pause control.
//
// Critical property: pausing does NOT stop Tick. The game loop keeps calling
// it, so REPL forms keep draining and effects keep flowing — you can still
// evaluate, inspect, and log while paused. Only the registered tick handlers
// are skipped. If the loop stopped calling Tick instead, the REPL would go
// deaf at exactly the moment you wanted to use it.

// defaultStepDT is the fixed timestep used while single-stepping, so stepping
// is deterministic instead of depending on how long you sat at the prompt.
const defaultStepDT = 1.0 / 60.0

func (k *kernel) installControl() {
	k.define("pause", func(args []Value) (Value, error) {
		k.paused = true
		k.stepsLeft = 0
		return String("paused"), nil
	})

	k.define("resume", func(args []Value) (Value, error) {
		k.paused = false
		k.stepsLeft = 0
		return String("running"), nil
	})

	k.define("paused?", func(args []Value) (Value, error) {
		return Bool(k.paused), nil
	})

	// (step) runs one frame; (step n) runs n. Stays paused afterward.
	k.define("step", func(args []Value) (Value, error) {
		n := 1.0
		if len(args) == 1 {
			var err error
			n, err = wantNumber(args[0], 0)
			if err != nil {
				return Nil, err
			}
			if n < 1 {
				return Nil, fmt.Errorf("want a positive frame count, got %g", n)
			}
		} else if len(args) > 1 {
			return Nil, fmt.Errorf("want (step) or (step n), got %d arguments", len(args))
		}
		k.paused = true
		k.stepsLeft = int(n)
		return String(fmt.Sprintf("stepping %d frame(s)", int(n))), nil
	})

	// last-effects reports what the previous frame's handlers decided, as data,
	// before anything was applied. This is the payoff for effects-as-values:
	// there is no other way to see a frame's decisions in isolation.
	k.define("last-effects", func(args []Value) (Value, error) {
		out := make([]Value, 0, len(k.lastEffects))
		for _, e := range k.lastEffects {
			out = append(out, String(e.Describe()))
		}
		return List(out), nil
	})

	// env-names lists what is actually bound in the global environment — the
	// "what does this image contain" view.
	k.define("env-names", func(args []Value) (Value, error) {
		names := k.global.Names()
		sortStrings(names)
		out := make([]Value, len(names))
		for i, n := range names {
			out[i] = String(n)
		}
		return List(out), nil
	})
}

// shouldRunHandlers decides whether this tick advances the simulation, and
// consumes a step if one is pending.
func (k *kernel) shouldRunHandlers() bool {
	if !k.paused {
		return true
	}
	if k.stepsLeft > 0 {
		k.stepsLeft--
		return true
	}
	return false
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
