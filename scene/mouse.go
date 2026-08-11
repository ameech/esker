package scene

import "github.com/hajimehoshi/ebiten/v2"

type MouseLook struct {
    lastX, lastY int
    initialized  bool
}

func (m *MouseLook) Delta() (int, int) {
    x, y := ebiten.CursorPosition()
    if !m.initialized {
        m.lastX, m.lastY = x, y
        m.initialized = true
    }
    dx, dy := x-m.lastX, y-m.lastY
    m.lastX, m.lastY = x, y
    return dx, dy
}
