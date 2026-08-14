package esk

import "fmt"

// tickHandler stores a SYMBOL NAME, not a function value. That distinction is
// the whole point: holding the *Closure would freeze the definition at
// registration time, so redefining it at the REPL would have no effect. The
// name is resolved fresh every frame.
type tickHandler struct {
	symbol   string
	fails    int
	disabled bool
}

const maxHandlerFails = 3

// runTickHandlers calls every registered handler once, in registration order.
// A handler that errors is isolated: it doesn't stop the others, and after
// repeated failures it's quarantined so a broken function doesn't print 20
// identical stack traces per second.
func (k *kernel) runTickHandlers(facts *Facts) {
	// While single-stepping, use a fixed timestep so stepping is deterministic
	// rather than reflecting how long you sat at the prompt.
	step := facts.DT
	if k.paused {
		step = defaultStepDT
	}
	dt := Number(step)

	for i := range k.tickHandlers {
		h := &k.tickHandlers[i]
		if h.disabled {
			continue
		}

		fn, ok := k.global.Lookup(h.symbol) // resolved at call time, every frame
		if !ok {
			k.handlerFailed(h, fmt.Errorf("undefined symbol: %s", h.symbol))
			continue
		}

		k.depth = 0
		if _, err := k.safeApply(fn, []Value{dt}); err != nil {
			k.handlerFailed(h, err)
			continue
		}
		h.fails = 0
	}
}

func (k *kernel) handlerFailed(h *tickHandler, err error) {
	h.fails++
	fmt.Printf("tick handler %s failed: %v\n", h.symbol, err)
	if h.fails >= maxHandlerFails {
		h.disabled = true
		fmt.Printf("tick handler %s disabled after %d failures; redefine it to re-arm\n",
			h.symbol, maxHandlerFails)
	}
}

// rearm re-enables every disabled handler. Called whenever define writes to the
// global env.
//
// It deliberately re-arms ALL of them, not just a handler matching name. The
// registered symbol is usually a dispatcher — tick-entities — while the thing
// you actually broke and then fixed is several calls downstream, like
// grunt-chase. Matching on name would mean a quarantined handler almost never
// came back, since you rarely redefine the dispatcher itself.
//
// Any global define means the author is actively editing, so retrying is the
// right guess. Worst case it fails three more times and re-quarantines.
func (k *kernel) rearm(name string) {
	for i := range k.tickHandlers {
		if k.tickHandlers[i].disabled {
			k.tickHandlers[i].disabled = false
			k.tickHandlers[i].fails = 0
			fmt.Printf("tick handler %s re-armed after %s was redefined\n",
				k.tickHandlers[i].symbol, name)
		}
	}
}

// safeApply wraps apply in a recover. Interpreter errors are ordinary error
// values; this is the backstop for bugs in hand-written Go builtins — an index
// out of range because a script passed something unanticipated.
func (k *kernel) safeApply(fn Value, args []Value) (v Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			v, err = Nil, fmt.Errorf("panic in host code: %v", r)
		}
	}()
	return k.apply(fn, args)
}

// apply calls a function from Go. Unlike eval's inline application path this
// does not trampoline, so it costs one Go frame — fine for a call originating
// at the tick boundary.
func (k *kernel) apply(fn Value, args []Value) (Value, error) {
	switch fn.Kind {
	case KindBuiltin:
		b := fn.Ref.(Builtin)
		v, err := b.Fn(args)
		if err != nil {
			return Nil, fmt.Errorf("%s: %w", b.Name, err)
		}
		return v, nil

	case KindClosure:
		c := fn.Ref.(*Closure)
		callEnv, err := bindParams(c, args)
		if err != nil {
			return Nil, err
		}
		var last Value
		for _, form := range c.Body {
			last, err = k.eval(form, callEnv)
			if err != nil {
				return Nil, err
			}
		}
		return last, nil
	}
	return Nil, fmt.Errorf("cannot call %s: %s", fn.TypeName(), fn)
}
