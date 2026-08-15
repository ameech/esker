package scene

// Input is already-interpreted player intent for one frame: no keycodes, no
// mouse coordinates, no Ebitengine. Whoever drives the scene is responsible for
// producing it, which is what keeps the binding layer in one place and lets the
// same Player be driven by a script, a demo playback, or a test.
//
// It is deliberately a separate type from esk.InputState even though the fields
// overlap. That type is the contract with the scripting kernel; this one is the
// contract with the scene. Collapsing them would make scene depend on the
// interpreter to move a player around.
type Input struct {
	Forward float64 // -1..1
	Strafe  float64 // -1..1
	Jump    bool

	// LookX and LookY are this frame's look delta in pixels, already accumulated
	// by the caller. Pixels rather than radians because sensitivity is a player
	// preference, and the scene is where that preference gets applied.
	LookX float64
	LookY float64
}
