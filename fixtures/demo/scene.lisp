; scene.lisp — map and spawns. Run ONCE at boot.
;
; Unlike tuning.lisp and behavior.lisp, this file has side effects: :load it
; twice and you get two players. That asymmetry is the reason to keep spawns in
; their own file. Use (reset-scene) below to restart deliberately.

(load-map "maps/e1m1.bsp")

; ---------------------------------------------------------------------------
; player
; ---------------------------------------------------------------------------
;
; spawn-tagged reserves the entity slot immediately and returns a handle
; synchronously, even though the actual spawn is applied by Go at the end of the
; tick. The tag is what other entities look the player up by — storing the
; handle in a global would go stale on reload and survive a despawn.

(define (spawn-player x y z)
  (begin
    (define p (spawn-tagged 'player 'player x y z))
    (entity-set! p 'kind 'player)
    (entity-set! p 'health 100)
    p))

; ---------------------------------------------------------------------------
; monsters
; ---------------------------------------------------------------------------
;
; Every property the behavior reads must be initialised here. (entity-get) on a
; missing key returns nil, and `(- nil dt)` is an error — which would trip the
; handler quarantine after three frames rather than crashing, but it's still a
; bug you'd rather not write.

(define (spawn-grunt x y z)
  (begin
    (define g (spawn 'grunt x y z))
    (entity-set! g 'kind 'grunt)
    (entity-set! g 'health 40)
    (entity-set! g 'state 'idle)
    (entity-set! g 'state-time 0)
    (entity-set! g 'cooldown 0)
    (entity-set! g 'last-seen 0)
    (entity-set! g 'target nil)
    g))

; ---------------------------------------------------------------------------
; the scene itself
; ---------------------------------------------------------------------------

(define (build-scene)
  (begin
    (spawn-player 0 64 0)
    (spawn-grunt 512 64 128)
    (spawn-grunt 512 64 -128)
    (spawn-grunt -640 64 320)
    (debug-log "scene built")))

(build-scene)

; ---------------------------------------------------------------------------
; live-editing notes
; ---------------------------------------------------------------------------
;
; With the process running, from `nc localhost 7777`:
;
;   (set! grunt-speed 400)                  ; they sprint, immediately
;   (set! grunt-sight-range 200)            ; near-blind, immediately
;   (set! show-ai-lines #t)                 ; draw AI target lines
;   (entity-set! (find-tagged 'player) 'health 1000)
;
; Redefine a behavior mid-fight and the next frame uses it — the handler stores
; the SYMBOL 'tick-entities, so every function it reaches is re-resolved:
;
;   (define (grunt-chase self dt) (debug-log "chase disabled"))
;
; Break one and it quarantines itself after three failures rather than spamming
; 60 errors a second; fix it and it re-arms automatically.
;
; Inspect rather than guess:
;
;   (entities)
;   (entity-get (car (entities)) 'state)
;   (last-effects)                          ; what the last frame decided
;   (tick-handlers)
