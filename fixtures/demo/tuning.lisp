; tuning.lisp — constants only.
;
; Safe to :load as often as you like: define is idempotent, so re-running this
; file just overwrites values. This is the file you edit while the game runs.

; --- player movement ---
(define player-speed        320)   ; units/sec on the ground
(define player-air-speed     60)   ; how much control you have mid-jump
(define player-jump-speed   270)
(define player-eye-height    56)

; --- monster movement ---
(define grunt-speed         120)
(define grunt-sight-range   900)
(define grunt-attack-range   64)
(define grunt-attack-damage  10)
(define grunt-attack-cooldown 1.2) ; seconds
(define grunt-give-up-time    3.0) ; seconds out of sight before returning to idle

; --- debug ---
(define show-ai-lines #f)          ; draw a line from each grunt to its target
