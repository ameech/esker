package esk

import (
	"fmt"
	"sort"
)

// Tuning binds Lisp names to real Go variables.
//
// The alternative — having Go look up a symbol in the global env every frame,
// like k.global.Lookup("player-speed") — couples engine code to string names
// with no error when you typo one: the lookup just misses and the value
// silently stays at its default. Registering pointers up front means a typo is
// an error at the prompt, immediately, naming the key that doesn't exist.
//
// Writes are applied directly rather than queued as effects. That's safe here
// because tuning values are scalars read by the game loop OUTSIDE of Tick, on
// the same goroutine — nothing is mid-read when the write lands. Engine state
// that the renderer walks (positions, entity lists) still goes through effects.
type Tuning struct {
	floats map[string]*float64
	ints   map[string]*int
	bools  map[string]*bool
	order  []string
}

func NewTuning() *Tuning {
	return &Tuning{
		floats: map[string]*float64{},
		ints:   map[string]*int{},
		bools:  map[string]*bool{},
	}
}

func (t *Tuning) Float(name string, p *float64) *Tuning {
	t.floats[name] = p
	t.order = append(t.order, name)
	return t
}

func (t *Tuning) Int(name string, p *int) *Tuning {
	t.ints[name] = p
	t.order = append(t.order, name)
	return t
}

func (t *Tuning) Bool(name string, p *bool) *Tuning {
	t.bools[name] = p
	t.order = append(t.order, name)
	return t
}

func (t *Tuning) set(name string, v Value) error {
	if p, ok := t.floats[name]; ok {
		f, ok := v.AsNumber()
		if !ok {
			return fmt.Errorf("%s wants a number, got %s", name, v.TypeName())
		}
		*p = f
		return nil
	}
	if p, ok := t.ints[name]; ok {
		f, ok := v.AsNumber()
		if !ok {
			return fmt.Errorf("%s wants a number, got %s", name, v.TypeName())
		}
		*p = int(f)
		return nil
	}
	if p, ok := t.bools[name]; ok {
		*p = v.Truthy()
		return nil
	}
	return fmt.Errorf("no tunable named %s (try (tunables))", name)
}

func (t *Tuning) get(name string) (Value, error) {
	if p, ok := t.floats[name]; ok {
		return Number(*p), nil
	}
	if p, ok := t.ints[name]; ok {
		return Number(float64(*p)), nil
	}
	if p, ok := t.bools[name]; ok {
		return Bool(*p), nil
	}
	return Nil, fmt.Errorf("no tunable named %s (try (tunables))", name)
}

func (t *Tuning) names() []string {
	out := append([]string(nil), t.order...)
	sort.Strings(out)
	return out
}

// SetTuning attaches a registry to the kernel. Call before starting the loop.
func (k *kernel) SetTuning(t *Tuning) { k.tuning = t }

func (k *kernel) installTuning() {
	k.define("tune", func(args []Value) (Value, error) {
		if len(args) != 2 {
			return Nil, fmt.Errorf("want (tune 'name value)")
		}
		if args[0].Kind != KindSymbol {
			return Nil, fmt.Errorf("want a quoted symbol like (tune 'player-speed 400)")
		}
		if k.tuning == nil {
			return Nil, fmt.Errorf("no tuning registry attached")
		}
		if err := k.tuning.set(args[0].Str, args[1]); err != nil {
			return Nil, err
		}
		return args[1], nil
	})

	k.define("tuned", func(args []Value) (Value, error) {
		if len(args) != 1 || args[0].Kind != KindSymbol {
			return Nil, fmt.Errorf("want (tuned 'name)")
		}
		if k.tuning == nil {
			return Nil, fmt.Errorf("no tuning registry attached")
		}
		return k.tuning.get(args[0].Str)
	})

	// (tunables) lists everything Go has exposed, with current values — the
	// "what can I actually change from here" view.
	k.define("tunables", func(args []Value) (Value, error) {
		if k.tuning == nil {
			return List(nil), nil
		}
		names := k.tuning.names()
		out := make([]Value, 0, len(names))
		for _, n := range names {
			v, err := k.tuning.get(n)
			if err != nil {
				continue
			}
			out = append(out, List([]Value{Symbol(n), v}))
		}
		return List(out), nil
	})
}
