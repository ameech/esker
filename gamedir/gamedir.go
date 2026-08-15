// Package gamedir resolves paths inside a game directory.
//
// A game directory is everything one game is made of — its maps, its art, and
// its scripts — in one place, so that running a different game means pointing
// esker at a different directory rather than editing Go. This is the id1/
// arrangement Quake used, and for the same reason: content should be swappable
// without a rebuild.
//
// The layout IS the contract; there is no manifest file:
//
//	games/demo/
//	  maps/        .map files, named by (load-map "jrbase1.map")
//	  textures/    .png, looked up by the name a brush face gives
//	  scripts/     .lisp, booted in the order below
//
// There is deliberately no meshes/ yet: nothing loads model files, so entities
// are drawn with meshes generated in code. Add the directory and an accessor
// here when there is a loader to go with it.
//
// Every path a script names is resolved relative to the directory and may not
// escape it, so a game dir can be treated as untrusted content.
package gamedir

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// BootOrder is the sequence startup scripts are loaded in, and the order
// matters:
//
//   - tuning.lisp is constants only, so it must land before anything reads them.
//   - behavior.lisp is definitions only, which makes it idempotent — reloading
//     it at the REPL cannot double anything up.
//   - scene.lisp has side effects (it spawns, it loads a map), so it goes last
//     and is the one file you do NOT casually re-run.
//
// A game that omits any of them still boots; missing scripts are skipped.
var BootOrder = []string{"tuning.lisp", "behavior.lisp", "scene.lisp"}

// Default is where a bare `esker` looks.
const Default = "games/demo"

type Dir struct {
	root string
}

// Open verifies the directory exists and resolves it to an absolute path, so
// that later lookups don't depend on the process's working directory.
func Open(path string) (*Dir, error) {
	if path == "" {
		path = Default
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("game directory %s: %w", path, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("game directory %s: not a directory", path)
	}
	return &Dir{root: abs}, nil
}

// Root is the absolute path of the game directory.
func (d *Dir) Root() string { return d.root }

// Name is the directory's base name, for window titles and logs.
func (d *Dir) Name() string { return filepath.Base(d.root) }

// Maps, Textures and Scripts are the asset subdirectories. They are returned
// whether or not they exist: a game with no textures is legal.
func (d *Dir) Maps() string     { return filepath.Join(d.root, "maps") }
func (d *Dir) Textures() string { return filepath.Join(d.root, "textures") }
func (d *Dir) Scripts() string  { return filepath.Join(d.root, "scripts") }

// Map resolves a map name against maps/. A bare name is the normal case
// — (load-map "jrbase1.map") — but a path with subdirectories works too.
func (d *Dir) Map(name string) (string, error) {
	return d.resolve("maps", name)
}

// Script resolves a script name against scripts/, for :load and the boot list.
func (d *Dir) Script(name string) (string, error) {
	return d.resolve("scripts", name)
}

// resolve joins name under sub and refuses anything containing a ".." element.
// Scripts name these paths, and a script is content rather than code you
// audited — "../../../etc/passwd" has to be an error rather than a read.
//
// The check is against the SUBDIRECTORY, not just the game directory: a name
// like "../textures/x.png" passed to Map would land back inside the game dir
// and so would survive a game-dir-boundary test, but an asset name with a ".."
// in it is a mistake worth reporting either way.
func (d *Dir) resolve(sub, name string) (string, error) {
	if filepath.IsAbs(name) {
		return "", fmt.Errorf("%s: must be relative to the game directory", name)
	}

	base := filepath.Join(d.root, sub)
	clean := filepath.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s: escapes %s/", name, sub)
	}

	full := filepath.Join(base, clean)
	// Belt and braces: whatever Clean did, the result must still be under base.
	if full != base && !strings.HasPrefix(full, base+string(filepath.Separator)) {
		return "", fmt.Errorf("%s: escapes the game directory", name)
	}
	return full, nil
}

// BootScripts returns the startup scripts that actually exist, in BootOrder.
func (d *Dir) BootScripts() []string {
	var out []string
	for _, name := range BootOrder {
		path := filepath.Join(d.Scripts(), name)
		if _, err := os.Stat(path); err == nil {
			out = append(out, path)
		}
	}
	return out
}
