; scene.lisp — map and spawns. Run ONCE at boot.
;
; Unlike tuning.lisp and behavior.lisp, this file has side effects: :load it
; twice and you get two players. That asymmetry is the reason to keep spawns in
; their own file. Use (reset-scene) below to restart deliberately.

; Resolved against this game directory's maps/, so the name is bare — a script
; cannot reach outside the game it belongs to.
(load-map "jrbase1.map")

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
    ; set-health, not (entity-set! ... 'health ...): damage decrements the
    ; engine's health, and a property of the same name would just sit there
    ; looking authoritative.
    (set-health p 100)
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
    (set-health g 40)
    (entity-set! g 'state 'idle)
    (entity-set! g 'state-time 0)
    (entity-set! g 'cooldown 0)
    (entity-set! g 'last-seen 0)
    (entity-set! g 'target nil)
    g))

; ---------------------------------------------------------------------------
; the scene itself
; ---------------------------------------------------------------------------

; Positions are in METERS, not Quake units. The engine is 1 unit = 1 meter and
; converts map geometry on load, so a spawn written in map coordinates would put
; things 32x too far out.
;
; Monsters come from the MAP, not from coordinates written here. A level designer
; already placed them in rooms, on ledges, behind doors; guessing offsets from
; the player start just buries them in walls or leaves them outside the level
; entirely. (map-entities 'monster_army) hands back exactly what the .map
; declares, and the classname is the map's, so supporting a new monster is a
; line in this file rather than a change to the engine.

(define (spawn-at-placement place)
  (begin
    (define x (car place))
    (define y (car (cdr place)))
    (define z (car (cdr (cdr place))))
    (define yaw (car (cdr (cdr (cdr place)))))
    ; Lift by the collision radius: Quake origins sit at floor level, and a
    ; sphere centred there starts half buried.
    (define g (spawn-grunt x (+ y 0.5) z))
    (set-yaw g yaw)
    g))

(define (populate class)
  (for-each spawn-at-placement (map-entities class)))

(define (build-scene x y z)
  (begin
    (spawn-player x y z)
    (populate 'monster_army)
    (populate 'monster_dog)
    (debug-log "scene built")))

; ---------------------------------------------------------------------------
; when to build it
; ---------------------------------------------------------------------------
;
; NOT at load time. (load-map ...) only QUEUES an effect — the map is applied on
; the first tick, so at this point in the file there is no world yet and
; (player-start) would answer for an empty level. So the scene builds itself on
; the first frame that has a map, then disarms.
;
; The flag is a global rather than something clever because :load-ing this file
; again should NOT rebuild the scene — you would get a second player. Reset it
; by hand, with (set! scene-built #f), when you actually mean to.

(define scene-built #f)

(define (build-scene-once dt)
  (if scene-built
      nil
      (if (map-loaded?)
          (begin
            (define start (player-start))
            (build-scene (car start)
                         (car (cdr start))
                         (car (cdr (cdr start))))
            (set! scene-built #t))
          nil)))

(on-tick 'build-scene-once)

; ---------------------------------------------------------------------------
; dying
; ---------------------------------------------------------------------------
;
; Damage removes an entity at zero health, and the player is an ordinary entity,
; so being cornered by grunts despawns you. Go follows the player entity with
; the camera and has nothing to follow once it is gone — the view freezes where
; you fell.
;
; Respawning is a game rule, not an engine one, so it lives here. A game that
; wanted a death screen instead would write that here instead.

(define (respawn-if-dead dt)
  (if (map-loaded?)
      (if (nil? (find-tagged 'player))
          (begin
            (define start (player-start))
            (spawn-player (car start)
                          (car (cdr start))
                          (car (cdr (cdr start))))
            (debug-log "respawned"))
          nil)
      nil))

(on-tick 'respawn-if-dead)

; ---------------------------------------------------------------------------
; live-editing notes
; ---------------------------------------------------------------------------
;
; With the process running, from `nc localhost 7777`:
;
;   (set! grunt-speed 400)                  ; they sprint, immediately
;   (set! grunt-sight-range 200)            ; near-blind, immediately
;   (set! show-ai-lines #t)                 ; draw AI target lines
;   (set-health (find-tagged 'player) 1000)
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
