package render

type Framebuffer struct {
    Width, Height int
    Pixels        []byte // RGBA, len = Width*Height*4
}

func NewFramebuffer(width, height int) *Framebuffer {
    return &Framebuffer{
        Width:  width,
        Height: height,
        Pixels: make([]byte, width*height*4),
    }
}

func (f *Framebuffer) SetPixel(x, y int, r, g, b uint8) {
	i := (y*f.Width + x) * 4
	f.Pixels[i] = r
	f.Pixels[i+1] = g
	f.Pixels[i+2] = b
	f.Pixels[i+3] = 255
}

func (f *Framebuffer) Clear() {
	f.Pixels = make([]byte, f.Width * f.Height * 4)
}
