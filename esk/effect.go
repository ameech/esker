package esk

import "fmt"

// InputState is the engine's already-interpreted input for this frame.
//
// Deliberately NOT raw keycodes: keeping the binding layer in Go means
// rebinding keys doesn't require editing behavior scripts, and scripts stay
// portable across input devices. Forward/Strafe are -1..1.
type InputState struct {
	Forward float64
	Strafe  float64
	Yaw     float64 // radians, camera-relative
	Pitch   float64

	Jump   bool
	Crouch bool
	Attack bool
	Use    bool
}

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
