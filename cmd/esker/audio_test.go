package main

import (
	"encoding/binary"
	"testing"
)

// samples decodes the interleaved stereo PCM back to mono samples.
func samples(pcm []byte) []int16 {
	out := make([]int16, len(pcm)/4)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(pcm[i*4:]))
	}
	return out
}

func TestJumpSoundIsWellFormed(t *testing.T) {
	pcm := jumpSound()

	if len(pcm)%4 != 0 {
		t.Fatalf("PCM length %d is not a whole number of stereo frames", len(pcm))
	}

	s := samples(pcm)
	if len(s) < sampleRate/20 {
		t.Errorf("only %d frames; the sound is shorter than 50ms", len(s))
	}

	// Both channels must carry the same signal, or it plays only on one side.
	for i := range s {
		l := int16(binary.LittleEndian.Uint16(pcm[i*4:]))
		r := int16(binary.LittleEndian.Uint16(pcm[i*4+2:]))
		if l != r {
			t.Fatalf("frame %d: left %d != right %d", i, l, r)
		}
	}

	loudest := 0
	for _, v := range s {
		if int(v) > loudest {
			loudest = int(v)
		}
	}
	if loudest == 0 {
		t.Error("the sound is silent")
	}
	if loudest >= 32767 {
		t.Errorf("peak %d is clipping", loudest)
	}
}

// The envelope has to bring the sound to rest. Cutting a waveform off mid-swing
// is a step change in the signal, and a step change is a click.
func TestJumpSoundDecaysToSilence(t *testing.T) {
	s := samples(jumpSound())

	tail := 0
	for _, v := range s[len(s)-64:] {
		if int(v) > tail {
			tail = int(v)
		} else if int(-v) > tail {
			tail = int(-v)
		}
	}

	peak := 0
	for _, v := range s {
		if int(v) > peak {
			peak = int(v)
		}
	}

	if float64(tail) > 0.15*float64(peak) {
		t.Errorf("ends at %d against a peak of %d; that will click", tail, peak)
	}
}

// A jump reads as "up" because the pitch rises. Zero crossings are a direct
// proxy for frequency, so the back half of the sound should cross more often
// than the front half.
func TestJumpSoundSweepsUpward(t *testing.T) {
	s := samples(jumpSound())
	half := len(s) / 2

	crossings := func(xs []int16) int {
		n := 0
		for i := 1; i < len(xs); i++ {
			if (xs[i-1] < 0) != (xs[i] < 0) {
				n++
			}
		}
		return n
	}

	early, late := crossings(s[:half]), crossings(s[half:])
	t.Logf("zero crossings: first half %d, second half %d", early, late)

	if late <= early {
		t.Errorf("pitch is not rising: %d crossings early, %d late", early, late)
	}
}

// A nil audio system is the headless case, and it has to be silent rather than
// a crash — every test in this package builds a Game without one.
func TestNilAudioSystemIsSilent(t *testing.T) {
	var a *audioSystem
	a.Play("jump") // must not panic
}
