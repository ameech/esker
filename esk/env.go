package esk

// Env is one frame of the scope chain. Lookup walks parents until it hits a
// binding, which is what makes redefinition at the REPL take effect: call sites
// resolve the symbol at call time, every time.
type Env struct {
	vars   map[string]Value
	parent *Env
}

func NewEnv(parent *Env) *Env {
	return &Env{
		vars:   make(map[string]Value, 8),
		parent: parent,
	}
}

func (e *Env) Lookup(name string) (Value, bool) {
	for env := e; env != nil; env = env.parent {
		if v, ok := env.vars[name]; ok {
			return v, true
		}
	}
	return Nil, false
}

// Define binds in this frame, shadowing any outer binding.
func (e *Env) Define(name string, v Value) {
	e.vars[name] = v
}

// Set assigns to an existing binding wherever it lives in the chain. Fails if
// the name was never defined — that distinction is the whole point of having
// set! separate from define.
func (e *Env) Set(name string, v Value) bool {
	for env := e; env != nil; env = env.parent {
		if _, ok := env.vars[name]; ok {
			env.vars[name] = v
			return true
		}
	}
	return false
}

// Names returns the bindings in this frame only. Useful for divergence
// detection against source files later on.
func (e *Env) Names() []string {
	out := make([]string, 0, len(e.vars))
	for k := range e.vars {
		out = append(out, k)
	}
	return out
}
