package esk

import "fmt"

func (k *kernel) define(name string, fn func(args []Value) (Value, error)) {
	k.global.Define(name, Value{Kind: KindBuiltin, Ref: Builtin{Name: name, Fn: fn}})
}

// Define is the exported half of define, for hosts registering game builtins.
// The internal install* groups keep using the lowercase one.
func (k *kernel) Define(name string, fn func(args []Value) (Value, error)) {
	k.define(name, fn)
}

// installBuiltins registers everything. Sub-installers are called from HERE and
// nowhere else, so adding a new group means editing one list — NewKernel does
// not need to know about them.
func (k *kernel) installBuiltins() {
	k.installMath()
	k.installControl()
	k.installTuning()
	k.installInput()

	k.define("+", numFold("+", 0, func(a, b float64) float64 { return a + b }))
	k.define("*", numFold("*", 1, func(a, b float64) float64 { return a * b }))

	k.define("-", func(args []Value) (Value, error) {
		if len(args) == 0 {
			return Nil, fmt.Errorf("want at least 1 argument")
		}
		acc, err := wantNumber(args[0], 0)
		if err != nil {
			return Nil, err
		}
		if len(args) == 1 {
			return Number(-acc), nil
		}
		for i, a := range args[1:] {
			f, err := wantNumber(a, i+1)
			if err != nil {
				return Nil, err
			}
			acc -= f
		}
		return Number(acc), nil
	})

	k.define("/", func(args []Value) (Value, error) {
		if len(args) < 2 {
			return Nil, fmt.Errorf("want at least 2 arguments")
		}
		acc, err := wantNumber(args[0], 0)
		if err != nil {
			return Nil, err
		}
		for i, a := range args[1:] {
			f, err := wantNumber(a, i+1)
			if err != nil {
				return Nil, err
			}
			if f == 0 {
				return Nil, fmt.Errorf("division by zero")
			}
			acc /= f
		}
		return Number(acc), nil
	})

	k.define("<", numCompare("<", func(a, b float64) bool { return a < b }))
	k.define(">", numCompare(">", func(a, b float64) bool { return a > b }))
	k.define("<=", numCompare("<=", func(a, b float64) bool { return a <= b }))
	k.define(">=", numCompare(">=", func(a, b float64) bool { return a >= b }))

	k.define("=", func(args []Value) (Value, error) {
		if len(args) != 2 {
			return Nil, fmt.Errorf("want 2 arguments, got %d", len(args))
		}
		return Bool(valuesEqual(args[0], args[1])), nil
	})

	k.define("not", func(args []Value) (Value, error) {
		if len(args) != 1 {
			return Nil, fmt.Errorf("want 1 argument, got %d", len(args))
		}
		return Bool(!args[0].Truthy()), nil
	})

	k.define("list", func(args []Value) (Value, error) {
		vs := make([]Value, len(args))
		copy(vs, args)
		return List(vs), nil
	})

	k.define("car", func(args []Value) (Value, error) {
		vs, err := wantList(args, 1)
		if err != nil {
			return Nil, err
		}
		if len(vs) == 0 {
			return Nil, fmt.Errorf("empty list")
		}
		return vs[0], nil
	})

	k.define("cdr", func(args []Value) (Value, error) {
		vs, err := wantList(args, 1)
		if err != nil {
			return Nil, err
		}
		if len(vs) == 0 {
			return Nil, fmt.Errorf("empty list")
		}
		rest := make([]Value, len(vs)-1)
		copy(rest, vs[1:])
		return List(rest), nil
	})

	k.define("cons", func(args []Value) (Value, error) {
		if len(args) != 2 {
			return Nil, fmt.Errorf("want 2 arguments, got %d", len(args))
		}
		tail, ok := args[1].AsList()
		if !ok {
			return Nil, fmt.Errorf("second argument must be a list, got %s", args[1].TypeName())
		}
		out := make([]Value, 0, len(tail)+1)
		out = append(out, args[0])
		out = append(out, tail...)
		return List(out), nil
	})

	k.define("len", func(args []Value) (Value, error) {
		vs, err := wantList(args, 1)
		if err != nil {
			return Nil, err
		}
		return Number(float64(len(vs))), nil
	})

	// --- effect-emitting builtins ---------------------------------------
	// These close over k, which is safe precisely because they only ever run
	// inside Tick, on the game-loop goroutine.

	k.define("debug-log", func(args []Value) (Value, error) {
		if len(args) != 1 {
			return Nil, fmt.Errorf("want 1 argument, got %d", len(args))
		}
		msg, ok := args[0].AsString()
		if !ok {
			msg = args[0].String()
		}
		k.queuedEffects = append(k.queuedEffects, CreateDebugLog(msg))
		return Nil, nil
	})

	// --- tick handler registration ---------------------------------------
	// These take a SYMBOL, not a function value: (on-tick 'update-enemies).
	// Storing the name is what keeps redefinition live.

	k.define("on-tick", func(args []Value) (Value, error) {
		if len(args) != 1 {
			return Nil, fmt.Errorf("want 1 argument, got %d", len(args))
		}
		if args[0].Kind != KindSymbol {
			return Nil, fmt.Errorf("want a quoted symbol like (on-tick 'update), got %s", args[0].TypeName())
		}
		name := args[0].Str
		for i := range k.tickHandlers {
			if k.tickHandlers[i].symbol == name {
				k.tickHandlers[i].disabled = false
				k.tickHandlers[i].fails = 0
				return Nil, nil // already registered; re-arm rather than duplicate
			}
		}
		k.tickHandlers = append(k.tickHandlers, tickHandler{symbol: name})
		return Nil, nil
	})

	k.define("off-tick", func(args []Value) (Value, error) {
		if len(args) != 1 || args[0].Kind != KindSymbol {
			return Nil, fmt.Errorf("want a quoted symbol like (off-tick 'update)")
		}
		name := args[0].Str
		for i := range k.tickHandlers {
			if k.tickHandlers[i].symbol == name {
				k.tickHandlers = append(k.tickHandlers[:i], k.tickHandlers[i+1:]...)
				return Nil, nil
			}
		}
		return Nil, fmt.Errorf("%s is not registered", name)
	})

	k.define("tick-handlers", func(args []Value) (Value, error) {
		out := make([]Value, 0, len(k.tickHandlers))
		for _, h := range k.tickHandlers {
			name := h.symbol
			if h.disabled {
				name += " (disabled)"
			}
			out = append(out, String(name))
		}
		return List(out), nil
	})

	// --- read-only queries against Facts ---------------------------------
	// Queries return immediately; only mutations go through the effect list.

	k.define("frame", func(args []Value) (Value, error) {
		if k.facts == nil {
			return Nil, fmt.Errorf("no facts available outside a tick")
		}
		return Number(float64(k.facts.Frame)), nil
	})

	k.define("dt", func(args []Value) (Value, error) {
		if k.facts == nil {
			return Nil, fmt.Errorf("no facts available outside a tick")
		}
		return Number(k.facts.DT), nil
	})

	k.define("world-foo", func(args []Value) (Value, error) {
		if k.facts == nil || k.facts.World == nil {
			return Nil, fmt.Errorf("no world available")
		}
		return String(k.facts.World.Foo), nil
	})
}

func numFold(name string, init float64, op func(a, b float64) float64) func([]Value) (Value, error) {
	return func(args []Value) (Value, error) {
		acc := init
		for i, a := range args {
			f, err := wantNumber(a, i)
			if err != nil {
				return Nil, err
			}
			acc = op(acc, f)
		}
		return Number(acc), nil
	}
}

func numCompare(name string, op func(a, b float64) bool) func([]Value) (Value, error) {
	return func(args []Value) (Value, error) {
		if len(args) != 2 {
			return Nil, fmt.Errorf("want 2 arguments, got %d", len(args))
		}
		a, err := wantNumber(args[0], 0)
		if err != nil {
			return Nil, err
		}
		b, err := wantNumber(args[1], 1)
		if err != nil {
			return Nil, err
		}
		return Bool(op(a, b)), nil
	}
}

func wantNumber(v Value, idx int) (float64, error) {
	f, ok := v.AsNumber()
	if !ok {
		return 0, fmt.Errorf("argument %d must be a number, got %s", idx, v.TypeName())
	}
	return f, nil
}

func wantList(args []Value, n int) ([]Value, error) {
	if len(args) != n {
		return nil, fmt.Errorf("want %d argument(s), got %d", n, len(args))
	}
	vs, ok := args[0].AsList()
	if !ok {
		return nil, fmt.Errorf("argument must be a list, got %s", args[0].TypeName())
	}
	return vs, nil
}

func valuesEqual(a, b Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case KindNumber, KindBool:
		return a.Num == b.Num
	case KindString, KindSymbol:
		return a.Str == b.Str
	case KindNil:
		return true
	case KindList:
		av, _ := a.AsList()
		bv, _ := b.AsList()
		if len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !valuesEqual(av[i], bv[i]) {
				return false
			}
		}
		return true
	}
	return a.Ref == b.Ref
}

// installInput registers the read-only input queries. They answer a question
// rather than mutating, so they return values immediately instead of queuing
// effects.
func (k *kernel) installInput() {
	// Input queries. Read-only and immediate — they answer a question rather
	// than mutating, so they return a value instead of queuing an effect.

	k.define("input-forward", func(args []Value) (Value, error) {
		if k.facts == nil {
			return Nil, fmt.Errorf("no input available outside a tick")
		}
		return Number(k.facts.Input.Forward), nil
	})

	k.define("input-strafe", func(args []Value) (Value, error) {
		if k.facts == nil {
			return Nil, fmt.Errorf("no input available outside a tick")
		}
		return Number(k.facts.Input.Strafe), nil
	})

	k.define("input-yaw", func(args []Value) (Value, error) {
		if k.facts == nil {
			return Nil, fmt.Errorf("no input available outside a tick")
		}
		return Number(k.facts.Input.Yaw), nil
	})

	k.define("input-pitch", func(args []Value) (Value, error) {
		if k.facts == nil {
			return Nil, fmt.Errorf("no input available outside a tick")
		}
		return Number(k.facts.Input.Pitch), nil
	})

	// key-down? takes a logical ACTION, not a physical key.
	k.define("key-down?", func(args []Value) (Value, error) {
		if len(args) != 1 || args[0].Kind != KindSymbol {
			return Nil, fmt.Errorf("want a quoted action like (key-down? 'jump)")
		}
		if k.facts == nil {
			return Nil, fmt.Errorf("no input available outside a tick")
		}
		in := k.facts.Input
		switch args[0].Str {
		case "jump":
			return Bool(in.Jump), nil
		case "crouch":
			return Bool(in.Crouch), nil
		case "attack":
			return Bool(in.Attack), nil
		case "use":
			return Bool(in.Use), nil
		}
		return Nil, fmt.Errorf("unknown action %s (try jump, crouch, attack, use)", args[0].Str)
	})

	k.define("nil?", func(args []Value) (Value, error) {
		if len(args) != 1 {
			return Nil, fmt.Errorf("want 1 argument, got %d", len(args))
		}
		return Bool(args[0].Kind == KindNil), nil
	})
}
