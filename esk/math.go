package esk

import (
	"fmt"
	"math"
)

// installMath adds integer-flavoured and general math operations.
//
// There is deliberately only one number type (float64). `/` is always float
// division; integer semantics are separate, explicitly-named operations. The
// alternative — making `/` return an int when both operands happen to be
// integral — makes the return type depend on runtime values, which is the
// Python 2 division trap.
//
// float64 holds integers exactly up to 2^53, so frame counters, entity handles
// and array indices are all safe.
func (k *kernel) installMath() {
	k.define("quotient", func(args []Value) (Value, error) {
		a, b, err := twoNumbers(args)
		if err != nil {
			return Nil, err
		}
		if b == 0 {
			return Nil, fmt.Errorf("division by zero")
		}
		return Number(math.Trunc(a / b)), nil // truncates toward zero
	})

	// mod takes the sign of the DIVISOR. This is what you want for wrapping:
	// (mod -1 360) is 359, not -1.
	k.define("mod", func(args []Value) (Value, error) {
		a, b, err := twoNumbers(args)
		if err != nil {
			return Nil, err
		}
		if b == 0 {
			return Nil, fmt.Errorf("modulo by zero")
		}
		r := math.Mod(a, b)
		if r != 0 && (r < 0) != (b < 0) {
			r += b
		}
		return Number(r), nil
	})

	// rem takes the sign of the DIVIDEND, matching Go's % operator.
	k.define("rem", func(args []Value) (Value, error) {
		a, b, err := twoNumbers(args)
		if err != nil {
			return Nil, err
		}
		if b == 0 {
			return Nil, fmt.Errorf("modulo by zero")
		}
		return Number(math.Mod(a, b)), nil
	})

	k.define("floor", oneNumber(math.Floor))
	k.define("ceil", oneNumber(math.Ceil))
	k.define("abs", oneNumber(math.Abs))
	k.define("sqrt", oneNumber(math.Sqrt))
	k.define("sin", oneNumber(math.Sin))
	k.define("cos", oneNumber(math.Cos))

	// Round half away from zero, so -0.5 rounds to -1. math.Round already does
	// this; naming it here because "round" is ambiguous across languages.
	k.define("round", oneNumber(math.Round))

	k.define("min", numReduce("min", math.Min))
	k.define("max", numReduce("max", math.Max))

	k.define("even?", intPredicate(func(n float64) bool { return math.Mod(n, 2) == 0 }))
	k.define("odd?", intPredicate(func(n float64) bool { return math.Abs(math.Mod(n, 2)) == 1 }))

	k.define("zero?", func(args []Value) (Value, error) {
		if len(args) != 1 {
			return Nil, fmt.Errorf("want 1 argument, got %d", len(args))
		}
		f, err := wantNumber(args[0], 0)
		if err != nil {
			return Nil, err
		}
		return Bool(f == 0), nil
	})

	// divides? is the readable form of the "every N frames" test, which is
	// otherwise (= 0 (mod (frame) n)) every time.
	k.define("divides?", func(args []Value) (Value, error) {
		a, b, err := twoNumbers(args)
		if err != nil {
			return Nil, err
		}
		if b == 0 {
			return Nil, fmt.Errorf("modulo by zero")
		}
		return Bool(math.Mod(a, b) == 0), nil
	})

	k.define("clamp", func(args []Value) (Value, error) {
		if len(args) != 3 {
			return Nil, fmt.Errorf("want (clamp x lo hi), got %d arguments", len(args))
		}
		x, err := wantNumber(args[0], 0)
		if err != nil {
			return Nil, err
		}
		lo, err := wantNumber(args[1], 1)
		if err != nil {
			return Nil, err
		}
		hi, err := wantNumber(args[2], 2)
		if err != nil {
			return Nil, err
		}
		if lo > hi {
			return Nil, fmt.Errorf("lo (%g) is greater than hi (%g)", lo, hi)
		}
		return Number(math.Max(lo, math.Min(hi, x))), nil
	})
}

func twoNumbers(args []Value) (float64, float64, error) {
	if len(args) != 2 {
		return 0, 0, fmt.Errorf("want 2 arguments, got %d", len(args))
	}
	a, err := wantNumber(args[0], 0)
	if err != nil {
		return 0, 0, err
	}
	b, err := wantNumber(args[1], 1)
	if err != nil {
		return 0, 0, err
	}
	return a, b, nil
}

func oneNumber(fn func(float64) float64) func([]Value) (Value, error) {
	return func(args []Value) (Value, error) {
		if len(args) != 1 {
			return Nil, fmt.Errorf("want 1 argument, got %d", len(args))
		}
		f, err := wantNumber(args[0], 0)
		if err != nil {
			return Nil, err
		}
		return Number(fn(f)), nil
	}
}

func numReduce(name string, fn func(a, b float64) float64) func([]Value) (Value, error) {
	return func(args []Value) (Value, error) {
		if len(args) == 0 {
			return Nil, fmt.Errorf("want at least 1 argument")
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
			acc = fn(acc, f)
		}
		return Number(acc), nil
	}
}

func intPredicate(fn func(float64) bool) func([]Value) (Value, error) {
	return func(args []Value) (Value, error) {
		if len(args) != 1 {
			return Nil, fmt.Errorf("want 1 argument, got %d", len(args))
		}
		f, err := wantNumber(args[0], 0)
		if err != nil {
			return Nil, err
		}
		if f != math.Trunc(f) {
			return Nil, fmt.Errorf("want a whole number, got %g", f)
		}
		return Bool(fn(f)), nil
	}
}
