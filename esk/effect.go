package esk

import "fmt"

// TODO: move to a different package once the engine side exists.
type InputState struct{}

// TODO: move to a different package once the engine side exists.
type World struct {
	Foo string
}

// Effect is a description of a mutation, not the mutation itself. Scripts
// return these; the game loop applies them. A script that errors halfway
// through leaves a partial list the caller can discard wholesale.
type Effect interface {
	isEffect()
	Execute()
	// Describe renders the effect as data, for inspection before it is applied.
	Describe() string
}

type DebugLog struct {
	Message string
}

func CreateDebugLog(msg string) DebugLog { return DebugLog{Message: msg} }

func (DebugLog) isEffect() {}

func (d DebugLog) Execute() { fmt.Println("debug:", d.Message) }

func (d DebugLog) Describe() string { return fmt.Sprintf("(debug-log %q)", d.Message) }
