package esk

import (
	"strings"
	"testing"
	"time"
)

// evalTop is a test helper: evaluate source in the global env, return the last value.
func evalTop(t *testing.T, k *kernel, src string) (Value, error) {
	t.Helper()
	nodes, err := Read(src)
	if err != nil {
		return Nil, err
	}
	k.depth = 0
	var last Value
	for _, n := range nodes {
		last, err = k.eval(n, k.global)
		if err != nil {
			return Nil, err
		}
	}
	return last, nil
}

func newTestKernel() *kernel {
	return NewKernel().(*kernel)
}

func TestReader(t *testing.T) {
	cases := []struct{ src, want string }{
		{"(+ 1 2)", "(+ 1 2)"},
		{"'foo", "(quote foo)"},
		{"'(1 2 3)", "(quote (1 2 3))"},
		{`"hi there"`, `"hi there"`},
		{"(a (b (c)))", "(a (b (c)))"},
		{"; comment\n(+ 1 2)", "(+ 1 2)"},
		{`(f "a\nb")`, `(f "a\nb")`},
	}
	for _, c := range cases {
		nodes, err := Read(c.src)
		if err != nil {
			t.Fatalf("Read(%q): %v", c.src, err)
		}
		if len(nodes) != 1 {
			t.Fatalf("Read(%q): got %d forms, want 1", c.src, len(nodes))
		}
		if got := nodes[0].String(); got != c.want {
			t.Errorf("Read(%q) = %s, want %s", c.src, got, c.want)
		}
	}
}

func TestReaderErrors(t *testing.T) {
	for _, src := range []string{"(+ 1 2", `"unterminated`, ")"} {
		if _, err := Read(src); err == nil {
			t.Errorf("Read(%q): expected error", src)
		}
	}
}

func TestArithmeticAndPredicates(t *testing.T) {
	k := newTestKernel()
	cases := []struct{ src, want string }{
		{"(+ 1 2 3)", "6"},
		{"(- 10 3)", "7"},
		{"(- 5)", "-5"},
		{"(* 2 3 4)", "24"},
		{"(/ 10 4)", "2.5"},
		{"(< 1 2)", "#t"},
		{"(>= 1 2)", "#f"},
		{`(= "a" "a")`, "#t"},
		{"(not #f)", "#t"},
		{"(+ 1 (* 2 3))", "7"},
	}
	for _, c := range cases {
		v, err := evalTop(t, k, c.src)
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		if got := v.String(); got != c.want {
			t.Errorf("%s = %s, want %s", c.src, got, c.want)
		}
	}
}

func TestSpecialForms(t *testing.T) {
	k := newTestKernel()
	cases := []struct{ src, want string }{
		{"(if #t 1 2)", "1"},
		{"(if #f 1 2)", "2"},
		{"(if (< 1 2) 'yes 'no)", "yes"},
		{"(quote (1 2 3))", "(1 2 3)"},
		{"'(a b c)", "(a b c)"},
		{"(begin 1 2 3)", "3"},
		{"(define x 42) x", "42"},
		{"(define y 1) (set! y 99) y", "99"},
		{"((lambda (a b) (+ a b)) 3 4)", "7"},
	}
	for _, c := range cases {
		v, err := evalTop(t, k, c.src)
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		if got := v.String(); got != c.want {
			t.Errorf("%s = %s, want %s", c.src, got, c.want)
		}
	}
}

// if must not evaluate the untaken branch — this is why it can't be a function.
func TestIfDoesNotEvaluateUntakenBranch(t *testing.T) {
	k := newTestKernel()
	if _, err := evalTop(t, k, "(if #t 1 (undefined-symbol-here))"); err != nil {
		t.Fatalf("untaken branch was evaluated: %v", err)
	}
	if _, err := evalTop(t, k, "(if #f (undefined-symbol-here) 2)"); err != nil {
		t.Fatalf("untaken branch was evaluated: %v", err)
	}
}

func TestClosuresCaptureEnv(t *testing.T) {
	k := newTestKernel()
	_, err := evalTop(t, k, `
		(define (make-adder n)
		  (lambda (x) (+ x n)))
		(define add5 (make-adder 5))
	`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := evalTop(t, k, "(add5 10)")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "15" {
		t.Errorf("add5(10) = %s, want 15", v)
	}
}

// The whole point of the design: a call site resolves the symbol at call time,
// so redefining a function is a map write and callers pick it up immediately.
func TestRedefinitionIsLive(t *testing.T) {
	k := newTestKernel()
	_, err := evalTop(t, k, `
		(define (speed) 10)
		(define (report) (* (speed) 2))
	`)
	if err != nil {
		t.Fatal(err)
	}

	v, _ := evalTop(t, k, "(report)")
	if v.String() != "20" {
		t.Fatalf("before redefine: got %s, want 20", v)
	}

	// Redefine only the inner function. report was never relinked.
	if _, err := evalTop(t, k, "(define (speed) 50)"); err != nil {
		t.Fatal(err)
	}

	v, _ = evalTop(t, k, "(report)")
	if v.String() != "100" {
		t.Errorf("after redefine: got %s, want 100 (hot-swap failed)", v)
	}
}

func TestRecursion(t *testing.T) {
	k := newTestKernel()
	_, err := evalTop(t, k, `
		(define (fact n)
		  (if (<= n 1) 1 (* n (fact (- n 1)))))
	`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := evalTop(t, k, "(fact 10)")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "3628800" {
		t.Errorf("fact(10) = %s", v)
	}
}

// A tail-recursive loop far deeper than maxDepth must not blow the Go stack or
// trip the depth guard, because the trampoline rebinds instead of recursing.
func TestTailCallsDoNotGrowStack(t *testing.T) {
	k := newTestKernel()
	_, err := evalTop(t, k, `
		(define (count-to n acc)
		  (if (>= acc n) acc (count-to n (+ acc 1))))
	`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := evalTop(t, k, "(count-to 100000 0)")
	if err != nil {
		t.Fatalf("tail call failed at depth: %v", err)
	}
	if v.String() != "100000" {
		t.Errorf("got %s, want 100000", v)
	}
}

// Non-tail recursion must hit the guard rather than fatally overflowing Go's
// stack, which recover() cannot catch.
func TestRecursionLimitCaught(t *testing.T) {
	k := newTestKernel()
	_, err := evalTop(t, k, `(define (boom n) (+ 1 (boom n)))`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = evalTop(t, k, "(boom 1)")
	if err == nil {
		t.Fatal("expected recursion limit error")
	}
	if !strings.Contains(err.Error(), "recursion limit") {
		t.Errorf("got %v, want recursion limit error", err)
	}
}

func TestListOps(t *testing.T) {
	k := newTestKernel()
	cases := []struct{ src, want string }{
		{"(list 1 2 3)", "(1 2 3)"},
		{"(car (list 1 2 3))", "1"},
		{"(cdr (list 1 2 3))", "(2 3)"},
		{"(cons 0 (list 1 2))", "(0 1 2)"},
		{"(len (list 1 2 3))", "3"},
	}
	for _, c := range cases {
		v, err := evalTop(t, k, c.src)
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		if got := v.String(); got != c.want {
			t.Errorf("%s = %s, want %s", c.src, got, c.want)
		}
	}
}

func TestVariadic(t *testing.T) {
	k := newTestKernel()
	_, err := evalTop(t, k, `(define (tally . xs) (len xs))`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := evalTop(t, k, "(tally 1 2 3 4)")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "4" {
		t.Errorf("got %s, want 4", v)
	}
}

func TestErrors(t *testing.T) {
	k := newTestKernel()
	cases := []struct{ src, contains string }{
		{"(nope)", "undefined symbol"},
		{"(+ 1 \"a\")", "must be a number"},
		{"(1 2 3)", "cannot call number"},
		{"()", "empty application"},
		{"(set! never-defined 1)", "not defined"},
		{"(car (list))", "empty list"},
		{"(/ 1 0)", "division by zero"},
	}
	for _, c := range cases {
		_, err := evalTop(t, k, c.src)
		if err == nil {
			t.Errorf("%s: expected error", c.src)
			continue
		}
		if !strings.Contains(err.Error(), c.contains) {
			t.Errorf("%s: got %q, want it to contain %q", c.src, err, c.contains)
		}
	}
}

func TestArityError(t *testing.T) {
	k := newTestKernel()
	if _, err := evalTop(t, k, "(define (f a b) a)"); err != nil {
		t.Fatal(err)
	}
	_, err := evalTop(t, k, "(f 1)")
	if err == nil || !strings.Contains(err.Error(), "want 2 argument") {
		t.Errorf("got %v, want arity error naming f", err)
	}
}

// pump ticks until the kernel has produced at least one effect, or the
// deadline passes. Run blocks until a Tick drains it, so the test must keep
// ticking rather than spinning a fixed number of times.
func pump(t *testing.T, k Kernel, facts *Facts, done <-chan error) []Effect {
	t.Helper()
	deadline := time.After(5 * time.Second)
	var effects []Effect
	for {
		e, err := k.Tick(facts)
		if err != nil {
			t.Fatalf("Tick: %v", err)
		}
		effects = append(effects, e...)

		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			// Drain one more tick in case effects landed on this pass.
			e, _ := k.Tick(facts)
			return append(effects, e...)
		case <-deadline:
			t.Fatal("timed out waiting for Run to complete")
		default:
		}
		time.Sleep(time.Millisecond)
	}
}

// End-to-end: Run queues, Tick drains and evaluates, effects come back out.
func TestTickDrainsAndReturnsEffects(t *testing.T) {
	k := NewKernel()

	done := make(chan error, 1)
	go func() { _, err := k.Run(`(debug-log "and we're debugging")`); done <- err }()

	effects := pump(t, k, &Facts{World: &World{Foo: "world"}}, done)

	if len(effects) != 1 {
		t.Fatalf("got %d effects, want 1", len(effects))
	}
	d, ok := effects[0].(DebugLog)
	if !ok {
		t.Fatalf("got %T, want DebugLog", effects[0])
	}
	if d.Message != "and we're debugging" {
		t.Errorf("got %q", d.Message)
	}
}

// The bug in the original: clear() zeroes elements in place, so the caller's
// slice ends up holding nil interfaces. Ownership transfer must be clean.
func TestEffectsAreNotClobberedByNextTick(t *testing.T) {
	k := NewKernel()
	facts := &Facts{World: &World{Foo: "world"}}

	done := make(chan error, 1)
	go func() { _, err := k.Run(`(debug-log "first")`); done <- err }()
	first := pump(t, k, facts, done)
	if len(first) != 1 {
		t.Fatalf("got %d effects, want 1", len(first))
	}

	done2 := make(chan error, 1)
	go func() { _, err := k.Run(`(debug-log "second")`); done2 <- err }()
	second := pump(t, k, facts, done2)
	if len(second) != 1 {
		t.Fatalf("got %d effects on second pass, want 1", len(second))
	}

	if first[0] == nil {
		t.Fatal("first tick's effect was zeroed by a later tick")
	}
	if d := first[0].(DebugLog); d.Message != "first" {
		t.Errorf("first effect became %q", d.Message)
	}
	if d := second[0].(DebugLog); d.Message != "second" {
		t.Errorf("second effect was %q", d.Message)
	}
}

// Facts are readable during a tick and unavailable outside one.
func TestFactsLifetime(t *testing.T) {
	k := NewKernel()

	done := make(chan error, 1)
	go func() { _, err := k.Run(`(debug-log (world-foo))`); done <- err }()
	effects := pump(t, k, &Facts{Frame: 7, World: &World{Foo: "world"}}, done)

	if len(effects) != 1 {
		t.Fatalf("got %d effects, want 1", len(effects))
	}
	if d := effects[0].(DebugLog); d.Message != "world" {
		t.Errorf("got %q, want world", d.Message)
	}

	if k.(*kernel).facts != nil {
		t.Error("facts outlived the tick")
	}
}

func TestComplete(t *testing.T) {
	cases := []struct {
		src     string
		done    bool
		wantErr bool
	}{
		{"(+ 1 2)", true, false},
		{"(+ 1 2", false, false},
		{"(define (f x)\n  (if (< x 1)", false, false},
		{"(define (f x)\n  (* x 2))", true, false},
		{`(f "a)b")`, true, false}, // paren inside a string doesn't count
		{`(f "unclosed`, false, false},
		{"(f) ; )))", true, false}, // paren inside a comment doesn't count
		{`(f "\"")`, true, false},  // escaped quote
		{")", false, true},         // can never be completed
		{"(f))", false, true},
	}
	for _, c := range cases {
		done, err := Complete(c.src)
		if (err != nil) != c.wantErr {
			t.Errorf("Complete(%q): err = %v, wantErr %v", c.src, err, c.wantErr)
			continue
		}
		if err == nil && done != c.done {
			t.Errorf("Complete(%q) = %v, want %v", c.src, done, c.done)
		}
	}
}

// A registered handler runs every tick, and redefining it takes effect on the
// next frame without re-registering — because the handler stores the symbol.
func TestTickHandlerRunsAndHotSwaps(t *testing.T) {
	k := NewKernel()
	facts := &Facts{DT: 0.05, World: &World{Foo: "world"}}

	done := make(chan error, 1)
	go func() {
		_, err := k.Run(`
			(define (update dt) (debug-log "v1"))
			(on-tick 'update)
		`)
		done <- err
	}()
	pump(t, k, facts, done)

	// Handler is live now; each tick should emit one effect.
	e, _ := k.Tick(facts)
	if len(e) != 1 {
		t.Fatalf("got %d effects, want 1 per tick", len(e))
	}
	if d := e[0].(DebugLog); d.Message != "v1" {
		t.Fatalf("got %q, want v1", d.Message)
	}

	// Redefine only the function. No re-registration.
	done2 := make(chan error, 1)
	go func() { _, err := k.Run(`(define (update dt) (debug-log "v2"))`); done2 <- err }()
	pump(t, k, facts, done2)

	e, _ = k.Tick(facts)
	if len(e) != 1 {
		t.Fatalf("got %d effects after redefine", len(e))
	}
	if d := e[0].(DebugLog); d.Message != "v2" {
		t.Errorf("got %q, want v2 (hot-swap failed)", d.Message)
	}
}

// A handler receives dt from Facts.
func TestTickHandlerReceivesDT(t *testing.T) {
	k := NewKernel()
	facts := &Facts{DT: 0.25, World: &World{Foo: "world"}}

	done := make(chan error, 1)
	go func() {
		_, err := k.Run(`
			(define (report dt) (debug-log (list "dt" dt)))
			(on-tick 'report)
		`)
		done <- err
	}()
	pump(t, k, facts, done)

	e, _ := k.Tick(facts)
	if len(e) != 1 {
		t.Fatalf("got %d effects", len(e))
	}
	if d := e[0].(DebugLog); d.Message != `("dt" 0.25)` {
		t.Errorf("got %q", d.Message)
	}
}

// A broken handler must not stop other handlers, and must quarantine itself
// rather than spamming an error every frame forever.
func TestBrokenHandlerIsQuarantinedThenReArmed(t *testing.T) {
	k := NewKernel()
	facts := &Facts{DT: 0.05, World: &World{Foo: "world"}}

	done := make(chan error, 1)
	go func() {
		_, err := k.Run(`
			(define (broken dt) (this-does-not-exist))
			(define (healthy dt) (debug-log "still running"))
			(on-tick 'broken)
			(on-tick 'healthy)
		`)
		done <- err
	}()
	pump(t, k, facts, done)

	// The healthy handler keeps producing effects even while broken fails.
	for i := 0; i < 5; i++ {
		e, _ := k.Tick(facts)
		if len(e) != 1 {
			t.Fatalf("tick %d: got %d effects, want the healthy handler to keep running", i, len(e))
		}
	}

	kk := k.(*kernel)
	var brokenH *tickHandler
	for i := range kk.tickHandlers {
		if kk.tickHandlers[i].symbol == "broken" {
			brokenH = &kk.tickHandlers[i]
		}
	}
	if brokenH == nil {
		t.Fatal("broken handler missing")
	}
	if !brokenH.disabled {
		t.Error("broken handler was never quarantined")
	}

	// Fixing the function at the REPL re-arms it automatically.
	done2 := make(chan error, 1)
	go func() { _, err := k.Run(`(define (broken dt) (debug-log "fixed"))`); done2 <- err }()
	pump(t, k, facts, done2)

	e, _ := k.Tick(facts)
	if len(e) != 2 {
		t.Fatalf("got %d effects, want 2 (both handlers live again)", len(e))
	}
}

// Handlers run in registration order, after REPL forms are drained.
func TestHandlerOrder(t *testing.T) {
	k := NewKernel()
	facts := &Facts{DT: 0.05, World: &World{Foo: "world"}}

	done := make(chan error, 1)
	go func() {
		_, err := k.Run(`
			(define (a dt) (debug-log "a"))
			(define (b dt) (debug-log "b"))
			(on-tick 'a)
			(on-tick 'b)
		`)
		done <- err
	}()
	pump(t, k, facts, done)

	e, _ := k.Tick(facts)
	if len(e) != 2 {
		t.Fatalf("got %d effects, want 2", len(e))
	}
	if e[0].(DebugLog).Message != "a" || e[1].(DebugLog).Message != "b" {
		t.Errorf("out of order: %q, %q", e[0].(DebugLog).Message, e[1].(DebugLog).Message)
	}
}

func TestOffTick(t *testing.T) {
	k := NewKernel()
	facts := &Facts{DT: 0.05, World: &World{Foo: "world"}}

	done := make(chan error, 1)
	go func() {
		_, err := k.Run(`
			(define (noisy dt) (debug-log "x"))
			(on-tick 'noisy)
		`)
		done <- err
	}()
	pump(t, k, facts, done)

	if e, _ := k.Tick(facts); len(e) != 1 {
		t.Fatalf("got %d effects before off-tick", len(e))
	}

	done2 := make(chan error, 1)
	go func() { _, err := k.Run(`(off-tick 'noisy)`); done2 <- err }()
	pump(t, k, facts, done2)

	if e, _ := k.Tick(facts); len(e) != 0 {
		t.Errorf("got %d effects after off-tick, want 0", len(e))
	}
}

// on-tick must reject a function value — that's the stale-closure trap.
func TestOnTickRejectsFunctionValue(t *testing.T) {
	k := newTestKernel()
	if _, err := evalTop(t, k, `(define (f dt) 1)`); err != nil {
		t.Fatal(err)
	}
	_, err := evalTop(t, k, `(on-tick f)`)
	if err == nil || !strings.Contains(err.Error(), "quoted symbol") {
		t.Errorf("got %v, want a message pointing at (on-tick 'f)", err)
	}
}

func TestIntegerOps(t *testing.T) {
	k := newTestKernel()
	cases := []struct{ src, want string }{
		// / stays float division, always.
		{"(/ 10 4)", "2.5"},
		{"(/ 10 5)", "2"},

		{"(quotient 10 4)", "2"},
		{"(quotient -10 4)", "-2"}, // truncates toward zero
		{"(quotient 10 -4)", "-2"},

		// mod follows the sign of the divisor — right for wrapping.
		{"(mod 10 3)", "1"},
		{"(mod -1 360)", "359"},
		{"(mod -10 3)", "2"},
		{"(mod 10 -3)", "-2"},

		// rem follows the sign of the dividend, like Go's %.
		{"(rem -10 3)", "-1"},
		{"(rem 10 -3)", "1"},

		{"(floor 2.7)", "2"},
		{"(floor -2.7)", "-3"},
		{"(ceil 2.1)", "3"},
		{"(round 2.5)", "3"},
		{"(round -2.5)", "-3"},
		{"(abs -4)", "4"},
		{"(sqrt 16)", "4"},
		{"(min 3 1 2)", "1"},
		{"(max 3 1 2)", "3"},
		{"(clamp 15 0 10)", "10"},
		{"(clamp -5 0 10)", "0"},
		{"(clamp 5 0 10)", "5"},

		{"(even? 4)", "#t"},
		{"(odd? -3)", "#t"},
		{"(zero? 0)", "#t"},
		{"(zero? 1)", "#f"},
		{"(divides? 40 20)", "#t"},
		{"(divides? 41 20)", "#f"},
	}
	for _, c := range cases {
		v, err := evalTop(t, k, c.src)
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		if got := v.String(); got != c.want {
			t.Errorf("%s = %s, want %s", c.src, got, c.want)
		}
	}
}

func TestMathErrors(t *testing.T) {
	k := newTestKernel()
	cases := []struct{ src, contains string }{
		{"(mod 1 0)", "modulo by zero"},
		{"(quotient 1 0)", "division by zero"},
		{"(even? 1.5)", "whole number"},
		{"(clamp 1 10 0)", "greater than"},
		{"(clamp 1 2)", "want (clamp x lo hi)"},
	}
	for _, c := range cases {
		_, err := evalTop(t, k, c.src)
		if err == nil {
			t.Errorf("%s: expected error", c.src)
			continue
		}
		if !strings.Contains(err.Error(), c.contains) {
			t.Errorf("%s: got %q, want %q", c.src, err, c.contains)
		}
	}
}

// Whole numbers print as integers; 2^53 is the exactness boundary.
func TestNumberFormatting(t *testing.T) {
	k := newTestKernel()
	cases := []struct{ src, want string }{
		{"(* 1 3628800)", "3628800"},
		{"3.6288e6", "3628800"},
		{"(/ 1 3)", "0.3333333333333333"},
		{"(- 0 0)", "0"},
		{"1e20", "1e+20"}, // past 2^53, exactness is gone, so show it
		{"(* 1.5 2)", "3"},
	}
	for _, c := range cases {
		v, err := evalTop(t, k, c.src)
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		if got := v.String(); got != c.want {
			t.Errorf("%s = %s, want %s", c.src, got, c.want)
		}
	}
}

// The factorial test's expected value changes now that integers print plainly.
func TestFactorialPrintsAsInteger(t *testing.T) {
	k := newTestKernel()
	if _, err := evalTop(t, k, `(define (fact n) (if (<= n 1) 1 (* n (fact (- n 1)))))`); err != nil {
		t.Fatal(err)
	}
	v, err := evalTop(t, k, "(fact 10)")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "3628800" {
		t.Errorf("fact(10) = %s, want 3628800", v)
	}
}

// The load-bearing property: while paused, handlers are skipped but the REPL
// still drains. If this breaks, you cannot inspect anything while paused.
func TestPauseKeepsREPLResponsive(t *testing.T) {
	k := NewKernel()
	facts := &Facts{DT: 0.05, World: &World{Foo: "world"}}

	done := make(chan error, 1)
	go func() {
		_, err := k.Run(`
			(define (beat dt) (debug-log "beat"))
			(on-tick 'beat)
		`)
		done <- err
	}()
	pump(t, k, facts, done)

	if e, _ := k.Tick(facts); len(e) != 1 {
		t.Fatalf("got %d effects while running, want 1", len(e))
	}

	// Pause.
	done2 := make(chan error, 1)
	go func() { _, err := k.Run(`(pause)`); done2 <- err }()
	pump(t, k, facts, done2)

	if !k.Paused() {
		t.Fatal("Paused() is false after (pause)")
	}
	for i := 0; i < 5; i++ {
		if e, _ := k.Tick(facts); len(e) != 0 {
			t.Fatalf("tick %d produced %d effects while paused", i, len(e))
		}
	}

	// The REPL must still work — this is the whole point.
	done3 := make(chan error, 1)
	go func() { _, err := k.Run(`(debug-log "typed while paused")`); done3 <- err }()
	got := pump(t, k, facts, done3)
	if len(got) != 1 {
		t.Fatalf("REPL produced %d effects while paused, want 1 — the REPL went deaf", len(got))
	}
	if d := got[0].(DebugLog); d.Message != "typed while paused" {
		t.Errorf("got %q", d.Message)
	}

	// Resume.
	done4 := make(chan error, 1)
	go func() { _, err := k.Run(`(resume)`); done4 <- err }()
	pump(t, k, facts, done4)
	if k.Paused() {
		t.Fatal("still paused after (resume)")
	}
	if e, _ := k.Tick(facts); len(e) != 1 {
		t.Errorf("got %d effects after resume, want 1", len(e))
	}
}

func TestStep(t *testing.T) {
	k := NewKernel()
	facts := &Facts{DT: 0.05, World: &World{Foo: "world"}}

	done := make(chan error, 1)
	go func() {
		_, err := k.Run(`
			(define (beat dt) (debug-log "beat"))
			(on-tick 'beat)
			(pause)
		`)
		done <- err
	}()
	pump(t, k, facts, done)

	if e, _ := k.Tick(facts); len(e) != 0 {
		t.Fatalf("got %d effects while paused", len(e))
	}

	// One step: exactly one frame runs. The step is consumed by the same tick
	// that drains it, so the effect comes back in that tick, not the next.
	done2 := make(chan error, 1)
	go func() { _, err := k.Run(`(step)`); done2 <- err }()
	e := pump(t, k, facts, done2)
	if len(e) != 1 {
		t.Fatalf("step produced %d effects, want 1", len(e))
	}
	if e2, _ := k.Tick(facts); len(e2) != 0 {
		t.Errorf("still running after step: %d effects", len(e2))
	}
	if !k.Paused() {
		t.Error("step should leave the kernel paused")
	}

	// (step 3) runs exactly three frames.
	done3 := make(chan error, 1)
	go func() { _, err := k.Run(`(step 3)`); done3 <- err }()
	total := len(pump(t, k, facts, done3))
	for i := 0; i < 6; i++ {
		e, _ := k.Tick(facts)
		total += len(e)
	}
	if total != 3 {
		t.Errorf("(step 3) produced %d effects across 6 ticks, want 3", total)
	}
}

// Stepping uses a fixed timestep so it doesn't depend on prompt latency.
func TestStepUsesFixedDT(t *testing.T) {
	k := NewKernel()
	facts := &Facts{DT: 9.99, World: &World{Foo: "world"}} // absurd wall-clock dt

	done := make(chan error, 1)
	go func() {
		_, err := k.Run(`
			(define (report dt) (debug-log (list "dt" dt)))
			(on-tick 'report)
			(pause)
			(step)
		`)
		done <- err
	}()
	e := pump(t, k, facts, done)

	var msg string
	if len(e) > 0 {
		msg = e[0].(DebugLog).Message
	}
	if !strings.Contains(msg, "0.0166") {
		t.Errorf("stepped dt = %q, want the fixed 1/60 timestep", msg)
	}
}

func TestLastEffects(t *testing.T) {
	k := NewKernel()
	facts := &Facts{DT: 0.05, World: &World{Foo: "world"}}

	done := make(chan error, 1)
	go func() {
		_, err := k.Run(`
			(define (beat dt) (debug-log "inspect me"))
			(on-tick 'beat)
		`)
		done <- err
	}()
	pump(t, k, facts, done)
	k.Tick(facts) // produce a frame worth of effects

	done2 := make(chan error, 1)
	go func() { _, err := k.Run(`(pause) (debug-log (car (last-effects)))`); done2 <- err }()
	got := pump(t, k, facts, done2)

	if len(got) == 0 {
		t.Fatal("no effects returned")
	}
	msg := got[len(got)-1].(DebugLog).Message
	if !strings.Contains(msg, "debug-log") || !strings.Contains(msg, "inspect me") {
		t.Errorf("last-effects gave %q", msg)
	}
}

func TestEnvNamesIncludesUserDefinitions(t *testing.T) {
	k := newTestKernel()
	if _, err := evalTop(t, k, `(define (my-thing x) x)`); err != nil {
		t.Fatal(err)
	}
	v, err := evalTop(t, k, `(env-names)`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(v.String(), "my-thing") {
		t.Error("env-names omitted a user definition")
	}
	if !strings.Contains(v.String(), "debug-log") {
		t.Error("env-names omitted a builtin")
	}
}

func TestStepErrors(t *testing.T) {
	k := newTestKernel()
	for _, src := range []string{"(step 0)", "(step -1)", "(step 1 2)"} {
		if _, err := evalTop(t, k, src); err == nil {
			t.Errorf("%s: expected error", src)
		}
	}
}
