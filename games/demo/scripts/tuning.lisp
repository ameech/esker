; tuning.lisp — constants only.
;
; Safe to :load as often as you like: define is idempotent, so re-running this
; file just overwrites values. This is the file you edit while the game runs.
;
; UNITS: meters and seconds. The engine is 1 unit = 1 meter and every rate is
; per-second, so these are directly comparable to real-world numbers. Quake's
; own values were in units of 1/32 meter — divide by 32 if you port one across.
;
; These are SCRIPT globals, changed with (set! ...). They are a different thing
; from the Go tunables changed with (tune 'name ...), which write straight into
; engine variables — see (tunables) for that list. Where a name appears in both,
; the script one governs script-driven entities and the Go one governs the
; engine's own player, until those two movement paths are merged.

; --- player movement ---
;
; player-speed is the speed you ACCELERATE TOWARD, not the speed you travel at.
; Air control is not a number here: the engine caps how much of your wish speed
; applies while airborne (scene.AirWishSpeedCap), so momentum carries you
; through a jump and input only steers. There is deliberately no
; player-air-speed — asking for a lower one made you brake in mid-air.
(define player-speed         9.0)  ; m/s on the ground
(define player-jump-speed   12.0)  ; m/s of upward impulse
(define player-eye-height    1.71)

; --- monster movement ---
(define grunt-speed          3.75)
(define grunt-sight-range   28.0)
(define grunt-attack-range    2.0)
(define grunt-attack-damage  10)
(define grunt-attack-cooldown 1.2) ; seconds
(define grunt-give-up-time    3.0) ; seconds out of sight before returning to idle

; --- debug ---
(define show-ai-lines #f)          ; draw a line from each grunt to its target

; ---------------------------------------------------------------------------
; engine tunables
; ---------------------------------------------------------------------------
;
; Everything above is a SCRIPT global: (define name value), read by
; behavior.lisp, changed later with (set! name value).
;
; Everything below writes into a Go variable, so it needs (tune 'name value)
; with a QUOTED name. These are the engine's own numbers — the movement solve
; and the renderer read them directly, and a typo is an error here rather than
; a value that silently does nothing. (tunables) lists them with their current
; values.
;
; Re-running this file applies whatever you have edited, so the loop is: change
; a number, :load scripts/tuning.lisp, feel the difference.

; --- movement feel ---
(tune 'friction        6)      ; ground deceleration; raise it to stop sooner
(tune 'stop-speed      3.125)  ; below this, friction acts as if you were this fast
(tune 'ground-accel    10)     ; how briskly you reach player-speed on foot
(tune 'air-accel       10)     ; how briskly you steer in the air
(tune 'air-cap         0.9375) ; how much speed air control may ADD — the number
                               ; separating steering from flying
(tune 'gravity        54)      ; m/s²; Quake's 800 units/s² at 32 units/m

; --- view ---
(tune 'fov             1.73)
(tune 'ambient         0.25)
(tune 'show-entities   #f)     ; wireframe boxes; entities have no models yet
