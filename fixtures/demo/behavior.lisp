; behavior.lisp — function definitions only, no spawns.
;
; This file contains nothing but `define`, which makes it idempotent: :load it a
; hundred times and nothing accumulates. Spawning lives in scene.lisp precisely
; because spawning is NOT idempotent.

; ---------------------------------------------------------------------------
; helpers
; ---------------------------------------------------------------------------

; Tail-recursive list walk. The trampoline in eval means this doesn't grow the
; Go stack, so it's fine over any number of entities.
(define (for-each fn items)
  (if (zero? (len items))
      nil
      (begin
        (fn (car items))
        (for-each fn (cdr items)))))

; Squared distance, to avoid a sqrt in the common "is it closer than X" test.
(define (dist2 a b)
  (begin
    (define dx (- (pos-x a) (pos-x b)))
    (define dy (- (pos-y a) (pos-y b)))
    (define dz (- (pos-z a) (pos-z b)))
    (+ (* dx dx) (+ (* dy dy) (* dz dz)))))

(define (within? a b range)
  (< (dist2 a b) (* range range)))

; ---------------------------------------------------------------------------
; player
; ---------------------------------------------------------------------------
;
; The player is an ordinary entity. The ONLY thing that distinguishes it from a
; monster is where its intent comes from: Facts.Input rather than world state.
; Both end up calling move-and-slide with a desired direction.

(define (act-player self dt)
  (begin
    ; Jump. grounded? reads the flag the PREVIOUS frame's collision solve wrote,
    ; which is where the one-frame read-back shows up. At 60Hz it's invisible.
    (if (grounded? self)
        (if (key-down? 'jump)
            (set-velocity-y self player-jump-speed)
            nil)
        nil)

    ; Movement intent in local space: input-forward/input-strafe are -1..1 and
    ; already resolved against camera yaw by the engine.
    (define speed (if (grounded? self) player-speed player-air-speed))

    ; move-and-slide does NOT move anything here. It queues an effect carrying
    ; this entity's handle. Go's apply loop resolves the handle and runs the
    ; sweep, so all the vector math stays out of the interpreter.
    (move-and-slide self
                    (* (input-strafe) speed)
                    0
                    (* (input-forward) speed))))

; ---------------------------------------------------------------------------
; grunt — a three-state machine driven off entity properties
; ---------------------------------------------------------------------------
;
; Per-entity state lives in the property map (entity-get / entity-set!), NOT in
; globals. Globals would be shared across every grunt in the level.

(define (act-grunt self dt)
  (begin
    (tick-cooldown self dt)
    (define state (entity-get self 'state))
    (if (= state 'idle)
        (grunt-idle self dt)
        (if (= state 'chase)
            (grunt-chase self dt)
            (if (= state 'attack)
                (grunt-attack self dt)
                ; Unknown state — repair rather than error out.
                (enter-state self 'idle))))))

(define (enter-state self next)
  (begin
    (entity-set! self 'state next)
    (entity-set! self 'state-time 0)))

(define (tick-cooldown self dt)
  (begin
    (define cd (entity-get self 'cooldown))
    (entity-set! self 'cooldown (max 0 (- cd dt)))
    (entity-set! self 'state-time (+ (entity-get self 'state-time) dt))))

; idle: stand still, look for the player.
(define (grunt-idle self dt)
  (begin
    (define target (find-tagged 'player))
    ; find-tagged returns nil if the player is dead or hasn't spawned yet, so
    ; every AI function has to tolerate that.
    (if (nil? target)
        nil
        (if (within? self target grunt-sight-range)
            (if (can-see? self target)
                (begin
                  (play-sound self 'grunt-sight)
                  (entity-set! self 'target target)
                  (enter-state self 'chase))
                nil)
            nil))))

; chase: walk toward the target, attack when close, give up if out of sight too long.
(define (grunt-chase self dt)
  (begin
    (define target (entity-get self 'target))
    (if (nil? target)
        (enter-state self 'idle)
        (begin
          (if (can-see? self target)
              (entity-set! self 'last-seen 0)
              (entity-set! self 'last-seen
                           (+ (entity-get self 'last-seen) dt)))

          (if show-ai-lines
              (draw-line (pos-x self) (pos-y self) (pos-z self)
                         (pos-x target) (pos-y target) (pos-z target))
              nil)

          (if (> (entity-get self 'last-seen) grunt-give-up-time)
              (enter-state self 'idle)
              (if (within? self target grunt-attack-range)
                  (enter-state self 'attack)
                  (begin
                    (face-toward self target)
                    ; Same call the player uses. One collision path for everything.
                    (move-and-slide self 0 0 grunt-speed))))))))

; attack: swing if the cooldown is up, otherwise hold.
(define (grunt-attack self dt)
  (begin
    (define target (entity-get self 'target))
    (if (nil? target)
        (enter-state self 'idle)
        (if (within? self target grunt-attack-range)
            (if (zero? (entity-get self 'cooldown))
                (begin
                  (face-toward self target)
                  (play-sound self 'grunt-swing)
                  (damage target grunt-attack-damage)
                  (entity-set! self 'cooldown grunt-attack-cooldown))
                nil)
            ; Player stepped out of range — resume chasing.
            (enter-state self 'chase)))))

; ---------------------------------------------------------------------------
; dispatch
; ---------------------------------------------------------------------------
;
; One registered handler walks every entity and dispatches on its 'kind
; property. Fine at this scale. If entity counts grow, the alternative is Go
; doing the iteration so it can skip dormant entities cheaply.

(define (act self dt)
  (begin
    (define kind (entity-get self 'kind))
    (if (= kind 'player)
        (act-player self dt)
        (if (= kind 'grunt)
            (act-grunt self dt)
            nil))))

(define (tick-entities dt)
  (for-each (lambda (e) (act e dt)) (entities)))

(on-tick 'tick-entities)
