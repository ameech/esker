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

// Effect is a DESCRIPTION of a mutation, not the mutation itself. Scripts
// return these; the host applies them.
//
// There is deliberately no Execute() method. An effect that moves an entity
// needs the level, the entity table and the collision code, and a no-argument
// Execute has nowhere to get them. The alternatives are both worse:
//
//   - Execute(host) would make this package depend on one specific game's types.
//   - Storing a back-pointer to the game inside each effect stops effects being
//     pure data, which is what makes them loggable, replayable and inspectable.
//
// So Effect is a marker plus Describe, and the HOST applies them with a type
// switch over its own concrete effect types. Those types don't have to live in
// this package at all — anything satisfying this interface works, so
// game-specific effects belong next to the builtins that create them.
type Effect interface {
	IsEffect()
	// Describe renders the effect as text, for (last-effects) and logging.
	Describe() string
}

// DebugLog is the one effect this package ships, because debug-log is a
// built-in rather than a game concept.
type DebugLog struct {
	Message string
}

func CreateDebugLog(msg string) DebugLog { return DebugLog{Message: msg} }

func (DebugLog) IsEffect() {}

func (d DebugLog) Describe() string { return fmt.Sprintf("(debug-log %q)", d.Message) }

// Emit queues an effect from a host-registered builtin. This is how game code
// adds its own effects without this package knowing what they are.
//
// Safe because builtins only ever run inside Tick, on the loop goroutine.
func (k *kernel) Emit(e Effect) { k.queuedEffects = append(k.queuedEffects, e) }
