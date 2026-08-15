package main

import (
	"log"
	"math"

	"github.com/hajimehoshi/ebiten/v2/audio"
)

// Audio lives here for the same reason input does: Ebitengine owns the device,
// and nothing under engine/ or game/ is allowed to know that. The host queues
// sound names as effects — (play-sound self 'jump) — and this drains the queue
// and makes a noise. Scripts never learn what a sample rate is.

const (
	sampleRate = 44100

	// soundVolume keeps a synthesized square-ish blip from being startling.
	soundVolume = 0.35

	// voices per clip. Two jumps can overlap — you can land and jump again
	// before the first sound finishes — and a player that is already playing
	// cannot be restarted without cutting itself off.
	voices = 3
)

type audioSystem struct {
	ctx   *audio.Context
	clips map[string][]*audio.Player
	next  map[string]int

	// warned tracks clip names nothing has a sound for, so an unknown clip is
	// reported once rather than sixty times a second. The demo's grunts already
	// emit sounds nobody has made yet.
	warned map[string]bool
}

func newAudioSystem() *audioSystem {
	a := &audioSystem{
		ctx:    audio.NewContext(sampleRate),
		clips:  map[string][]*audio.Player{},
		next:   map[string]int{},
		warned: map[string]bool{},
	}

	a.register("jump", jumpSound())
	return a
}

// register builds the voices for one clip up front. Allocating players during
// play would be an allocation in the frame that needed to be quiet.
func (a *audioSystem) register(name string, pcm []byte) {
	players := make([]*audio.Player, voices)
	for i := range players {
		p := a.ctx.NewPlayerFromBytes(pcm)
		p.SetVolume(soundVolume)
		players[i] = p
	}
	a.clips[name] = players
}

// Play starts a clip, taking the next voice in the ring. A nil audioSystem is a
// silent one, which is what the tests and any headless run get.
func (a *audioSystem) Play(name string) {
	if a == nil {
		return
	}

	players, ok := a.clips[name]
	if !ok {
		if !a.warned[name] {
			a.warned[name] = true
			log.Printf("no sound for %q", name)
		}
		return
	}

	i := a.next[name]
	a.next[name] = (i + 1) % len(players)

	p := players[i]
	if err := p.Rewind(); err != nil {
		return
	}
	p.Play()
}

// jumpSound synthesizes a short upward chirp: nobody has recorded anything, and
// a generated blip is honest placeholder audio in the way a generated mesh is an
// honest placeholder model.
//
// The pitch rises over the sound because that is what reads as "up" — the same
// trick a coin pickup uses. The amplitude decays exponentially so it ends
// cleanly instead of clicking, which is what an abrupt cut to zero sounds like.
func jumpSound() []byte {
	const (
		seconds   = 0.11
		startFreq = 320.0
		endFreq   = 700.0
	)

	n := int(sampleRate * seconds)
	pcm := make([]byte, n*4) // 16-bit, two channels

	phase := 0.0
	for i := range n {
		t := float64(i) / float64(n)

		// Sweep by integrating the frequency, rather than by evaluating
		// sin(2*pi*f(t)*t) — the latter is the classic chirp bug, where a
		// changing f makes the phase jump and the sweep audibly stutters.
		freq := startFreq + (endFreq-startFreq)*t
		phase += 2 * math.Pi * freq / sampleRate

		envelope := math.Exp(-4 * t)
		sample := int16(math.Sin(phase) * envelope * math.MaxInt16 * 0.8)

		lo := byte(sample)
		hi := byte(sample >> 8)

		pcm[i*4+0], pcm[i*4+1] = lo, hi // left
		pcm[i*4+2], pcm[i*4+3] = lo, hi // right
	}
	return pcm
}
