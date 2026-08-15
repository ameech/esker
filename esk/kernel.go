package esk

import (
	"fmt"
)

// maxDepth guards against Go stack overflow, which is a fatal runtime error
// that recover() cannot catch. Tail calls don't count against it.
const maxDepth = 1000

type Facts struct {
	DT    float64
	Frame uint64
	Input InputState
	World *World
}

type result struct {
	value Value
	err   error
}

type request struct {
	input string
	reply chan result
}

type Kernel interface {
	Tick(*Facts) ([]Effect, error)
	// Run evaluates source at the next tick boundary and returns the value of
	// the last form. Safe to call from any goroutine, including several at
	// once — this is the only exported method that is.
	Run(string) (Value, error)
	// Boot evaluates source immediately on the calling goroutine, for loading
	// files before the tick loop starts. Run would deadlock there: it waits for
	// a Tick that has not happened yet.
	Boot(string) (Value, error)
	// SetTuning attaches a registry of Go variables that scripts may change.
	// Call before the tick loop starts.
	SetTuning(*Tuning)
	// Paused reports whether tick handlers are currently suspended. The game
	// loop can use this to freeze its own simulation too. Safe to call from
	// the loop goroutine only.
	Paused() bool
	// Define registers a host builtin, which is how game code adds vocabulary
	// this package knows nothing about. Call before the tick loop starts.
	Define(name string, fn func(args []Value) (Value, error))
	// Emit queues an effect. Only call this from inside a builtin registered
	// with Define: it is safe because builtins only run inside Tick, on the
	// loop goroutine.
	Emit(Effect)
}

type kernel struct {
	requests chan request

	// Everything below is owned by the Tick goroutine. Run() never touches it.
	queuedEffects []Effect
	global        *Env
	depth         int
	facts         *Facts // valid only for the duration of a Tick
	tickHandlers  []tickHandler
	lastEffects   []Effect // previous frame's output, kept for inspection
	paused        bool
	stepsLeft     int
	started       bool // set on the first Tick; guards Boot
	tuning        *Tuning
}

func NewKernel() Kernel {
	k := &kernel{
		requests: make(chan request, 16),
		global:   NewEnv(nil),
	}
	k.installBuiltins()
	return k
}

// Tick drains any queued REPL forms, evaluates them on this goroutine, and
// hands back the effects accumulated since the last call. Ownership of the
// slice transfers to the caller.
func (k *kernel) Tick(facts *Facts) ([]Effect, error) {
	k.started = true
	k.facts = facts
	defer func() { k.facts = nil }()

	// 1. Drain queued REPL forms. Redefinitions land here, before any handler
	//    runs, so a frame never sees a half-applied change.
	for drained := false; !drained; {
		select {
		case req := <-k.requests:
			v, err := k.evalString(req.input)
			req.reply <- result{v, err}
		default:
			drained = true
		}
	}

	// 2. Run per-tick script handlers — unless paused. Note that step 1 above
	//    still ran, which is why the REPL stays responsive while paused.
	if k.shouldRunHandlers() {
		k.runTickHandlers(facts)
	}

	effects := k.queuedEffects
	k.queuedEffects = nil // not [:0] — the caller still holds the old backing array

	// Record every frame, including empty ones. Only recording non-empty frames
	// makes (last-effects) silently show an older frame's decisions, which is
	// worse than showing nothing: "the last frame did X" would be a lie.
	k.lastEffects = effects
	return effects, nil
}

// Boot evaluates source synchronously, before the tick loop is running.
// Calling Run at that point would block forever waiting for a Tick.
func (k *kernel) Boot(input string) (Value, error) {
	if k.started {
		return Nil, fmt.Errorf("Boot called after the tick loop started; use Run instead")
	}
	return k.evalString(input)
}

// Paused reports whether tick handlers are suspended.
func (k *kernel) Paused() bool { return k.paused }

// Run queues source for evaluation and blocks until the next Tick processes it.
// Safe to call from any goroutine; this is the only exported entry point that is.
func (k *kernel) Run(input string) (Value, error) {
	reply := make(chan result, 1)
	k.requests <- request{input, reply}
	r := <-reply
	return r.value, r.err
}

// evalString reads and evaluates every top-level form in input, returning the
// value of the last one. It does not print: the caller decides how to render a
// result, which is what lets the same kernel serve a terminal, a socket, and an
// editor plugin.
func (k *kernel) evalString(input string) (Value, error) {
	nodes, err := Read(input)
	if err != nil {
		return Nil, err
	}
	k.depth = 0 // belt and braces in case a previous eval unwound oddly
	last := Nil
	for _, n := range nodes {
		last, err = k.eval(n, k.global)
		if err != nil {
			return Nil, err
		}
	}
	return last, nil
}

func (k *kernel) eval(n Node, env *Env) (Value, error) {
	k.depth++
	defer func() { k.depth-- }()
	if k.depth > maxDepth {
		return Nil, fmt.Errorf("recursion limit exceeded (%d)", maxDepth)
	}

	// The loop is the tail-call trampoline: forms in tail position rebind n and
	// env and continue rather than recursing, so Go's stack doesn't grow.
	for {
		if !n.IsList {
			if v, ok := atomValue(n); ok {
				return v, nil // number, string, bool, nil
			}
			if v, ok := env.Lookup(n.Atom); ok {
				return v, nil // symbol
			}
			return Nil, fmt.Errorf("undefined symbol: %s", n.Atom)
		}

		if len(n.List) == 0 {
			return Nil, fmt.Errorf("empty application")
		}

		// Special forms come first because they do NOT evaluate their arguments.
		// `if` in particular cannot be a function: a function's args are all
		// evaluated before the call, so both branches would run.
		if head := n.List[0]; !head.IsList {
			switch head.Atom {

			case "quote":
				if len(n.List) != 2 {
					return Nil, fmt.Errorf("quote: want 1 argument, got %d", len(n.List)-1)
				}
				return nodeToValue(n.List[1]), nil

			case "if":
				if len(n.List) < 3 || len(n.List) > 4 {
					return Nil, fmt.Errorf("if: want (if cond then [else]), got %d parts", len(n.List))
				}
				cond, err := k.eval(n.List[1], env)
				if err != nil {
					return Nil, err
				}
				if cond.Truthy() {
					n = n.List[2]
					continue // tail position
				}
				if len(n.List) == 4 {
					n = n.List[3]
					continue // tail position
				}
				return Nil, nil

			case "define":
				return k.evalDefine(n, env)

			case "lambda":
				return k.makeClosure("", n.List[1:], env)

			case "set!":
				if len(n.List) != 3 {
					return Nil, fmt.Errorf("set!: want (set! name value)")
				}
				name := n.List[1]
				if name.IsList {
					return Nil, fmt.Errorf("set!: name must be a symbol")
				}
				v, err := k.eval(n.List[2], env)
				if err != nil {
					return Nil, err
				}
				if !env.Set(name.Atom, v) {
					return Nil, fmt.Errorf("set!: %s is not defined", name.Atom)
				}
				return Nil, nil

			case "begin":
				if len(n.List) == 1 {
					return Nil, nil
				}
				for _, form := range n.List[1 : len(n.List)-1] {
					if _, err := k.eval(form, env); err != nil {
						return Nil, err
					}
				}
				n = n.List[len(n.List)-1]
				continue // tail position
			}
		}

		// Ordinary application: evaluate the head, evaluate every argument,
		// then apply.
		fnVal, err := k.eval(n.List[0], env)
		if err != nil {
			return Nil, err
		}

		args := make([]Value, 0, len(n.List)-1)
		for _, argNode := range n.List[1:] {
			v, err := k.eval(argNode, env)
			if err != nil {
				return Nil, err
			}
			args = append(args, v)
		}

		switch fnVal.Kind {
		case KindBuiltin:
			b := fnVal.Ref.(Builtin)
			v, err := b.Fn(args)
			if err != nil {
				return Nil, fmt.Errorf("%s: %w", b.Name, err)
			}
			return v, nil

		case KindClosure:
			c := fnVal.Ref.(*Closure)
			callEnv, err := bindParams(c, args)
			if err != nil {
				return Nil, err
			}
			if len(c.Body) == 0 {
				return Nil, nil
			}
			for _, form := range c.Body[:len(c.Body)-1] {
				if _, err := k.eval(form, callEnv); err != nil {
					return Nil, err
				}
			}
			n, env = c.Body[len(c.Body)-1], callEnv
			continue // tail position — this is what makes recursion cheap

		default:
			return Nil, fmt.Errorf("cannot call %s: %s", fnVal.TypeName(), fnVal)
		}
	}
}

// evalDefine handles both (define name value) and the (define (f x) body...) sugar.
func (k *kernel) evalDefine(n Node, env *Env) (Value, error) {
	if len(n.List) < 3 {
		return Nil, fmt.Errorf("define: want (define name value) or (define (name args...) body...)")
	}
	target := n.List[1]

	if target.IsList {
		if len(target.List) == 0 || target.List[0].IsList {
			return Nil, fmt.Errorf("define: malformed function name")
		}
		name := target.List[0].Atom
		// Rebuild as a lambda: params come from the tail of the name list.
		lambdaParts := append([]Node{{IsList: true, List: target.List[1:]}}, n.List[2:]...)
		fn, err := k.makeClosure(name, lambdaParts, env)
		if err != nil {
			return Nil, err
		}
		env.Define(name, fn)
		if env == k.global {
			k.rearm(name)
		}
		return Nil, nil
	}

	v, err := k.eval(n.List[2], env)
	if err != nil {
		return Nil, err
	}
	// Name closures on definition so error messages are readable.
	if v.Kind == KindClosure {
		if c := v.Ref.(*Closure); c.Name == "" {
			c.Name = target.Atom
		}
	}
	env.Define(target.Atom, v)
	if env == k.global {
		k.rearm(target.Atom)
	}
	return Nil, nil
}

// makeClosure builds a closure from (params body...). The env pointer is
// captured, not copied, so a closure over globals sees later redefinitions.
func (k *kernel) makeClosure(name string, parts []Node, env *Env) (Value, error) {
	if len(parts) < 1 {
		return Nil, fmt.Errorf("lambda: want (lambda (params...) body...)")
	}
	paramNode := parts[0]

	c := &Closure{Name: name, Body: parts[1:], Env: env}

	if !paramNode.IsList {
		// (lambda args body...) — collect everything into one list parameter.
		c.Rest = paramNode.Atom
		return Value{Kind: KindClosure, Ref: c}, nil
	}

	for i, p := range paramNode.List {
		if p.IsList {
			return Nil, fmt.Errorf("lambda: parameter %d is not a symbol", i)
		}
		if p.Atom == "." {
			if i+1 >= len(paramNode.List) {
				return Nil, fmt.Errorf("lambda: '.' must be followed by a rest parameter")
			}
			c.Rest = paramNode.List[i+1].Atom
			break
		}
		c.Params = append(c.Params, p.Atom)
	}
	return Value{Kind: KindClosure, Ref: c}, nil
}

func bindParams(c *Closure, args []Value) (*Env, error) {
	if c.Rest == "" && len(args) != len(c.Params) {
		return nil, fmt.Errorf("%s: want %d argument(s), got %d", closureName(c), len(c.Params), len(args))
	}
	if len(args) < len(c.Params) {
		return nil, fmt.Errorf("%s: want at least %d argument(s), got %d", closureName(c), len(c.Params), len(args))
	}

	callEnv := NewEnv(c.Env)
	for i, p := range c.Params {
		callEnv.Define(p, args[i])
	}
	if c.Rest != "" {
		rest := make([]Value, len(args)-len(c.Params))
		copy(rest, args[len(c.Params):])
		callEnv.Define(c.Rest, List(rest))
	}
	return callEnv, nil
}

func closureName(c *Closure) string {
	if c.Name == "" {
		return "lambda"
	}
	return c.Name
}

// nodeToValue converts an unevaluated Node tree into data, for quote.
func nodeToValue(n Node) Value {
	if !n.IsList {
		if v, ok := atomValue(n); ok {
			return v
		}
		return Symbol(n.Atom)
	}
	vs := make([]Value, len(n.List))
	for i, c := range n.List {
		vs[i] = nodeToValue(c)
	}
	return List(vs)
}
