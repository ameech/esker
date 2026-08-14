package esk

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Kind tags the active field of a Value.
type Kind uint8

const (
	KindNil Kind = iota
	KindBool
	KindNumber
	KindString
	KindSymbol
	KindList // a quoted list, i.e. data
	KindClosure
	KindBuiltin
)

// Value is a tagged union. Numbers live in Num and strings/symbols in Str, so
// neither allocates. Only the heap-y kinds touch Ref.
type Value struct {
	Kind Kind
	Num  float64
	Str  string
	Ref  any // []Value | *Closure | Builtin
}

var (
	Nil   = Value{Kind: KindNil}
	True  = Value{Kind: KindBool, Num: 1}
	False = Value{Kind: KindBool, Num: 0}
)

func Number(f float64) Value { return Value{Kind: KindNumber, Num: f} }
func String(s string) Value  { return Value{Kind: KindString, Str: s} }
func Symbol(s string) Value  { return Value{Kind: KindSymbol, Str: s} }
func List(vs []Value) Value  { return Value{Kind: KindList, Ref: vs} }
func Bool(b bool) Value {
	if b {
		return True
	}
	return False
}

// Truthy follows the Scheme rule: only #f is false. Zero and the empty list
// are both true. Pick this now — changing it later silently breaks scripts.
func (v Value) Truthy() bool {
	return !(v.Kind == KindBool && v.Num == 0)
}

func (v Value) AsNumber() (float64, bool) {
	if v.Kind == KindNumber {
		return v.Num, true
	}
	return 0, false
}

func (v Value) AsString() (string, bool) {
	if v.Kind == KindString {
		return v.Str, true
	}
	return "", false
}

func (v Value) AsList() ([]Value, bool) {
	if v.Kind == KindList {
		vs, _ := v.Ref.([]Value)
		return vs, true
	}
	return nil, false
}

// Closure is a user-defined function: parameters, body, and the environment it
// was defined in. The captured env is a pointer, so a closure over globals sees
// later redefinitions.
type Closure struct {
	Name   string // for error messages only
	Params []string
	Rest   string // name for variadic tail, "" if fixed arity
	Body   []Node
	Env    *Env
}

// Builtin is a function implemented in Go.
type Builtin struct {
	Name string
	Fn   func(args []Value) (Value, error)
}

func (v Value) String() string {
	switch v.Kind {
	case KindNil:
		return "nil"
	case KindBool:
		if v.Num != 0 {
			return "#t"
		}
		return "#f"
	case KindNumber:
		return formatNumber(v.Num)
	case KindString:
		return strconv.Quote(v.Str)
	case KindSymbol:
		return v.Str
	case KindList:
		vs, _ := v.Ref.([]Value)
		parts := make([]string, len(vs))
		for i, e := range vs {
			parts[i] = e.String()
		}
		return "(" + strings.Join(parts, " ") + ")"
	case KindClosure:
		c := v.Ref.(*Closure)
		if c.Name != "" {
			return fmt.Sprintf("#<closure %s>", c.Name)
		}
		return "#<lambda>"
	case KindBuiltin:
		return fmt.Sprintf("#<builtin %s>", v.Ref.(Builtin).Name)
	}
	return "#<unknown>"
}

// TypeName is used in error messages.
func (v Value) TypeName() string {
	switch v.Kind {
	case KindNil:
		return "nil"
	case KindBool:
		return "bool"
	case KindNumber:
		return "number"
	case KindString:
		return "string"
	case KindSymbol:
		return "symbol"
	case KindList:
		return "list"
	case KindClosure, KindBuiltin:
		return "function"
	}
	return "unknown"
}

// formatNumber prints whole numbers as integers. There is only one number type,
// but frame counters and handles are whole values and reading them as
// "3.6288e+06" is miserable. Beyond 2^53 float64 can no longer represent
// integers exactly, so fall back to general formatting there.
func formatNumber(f float64) string {
	if f == math.Trunc(f) && !math.IsInf(f, 0) && math.Abs(f) < 1<<53 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}
