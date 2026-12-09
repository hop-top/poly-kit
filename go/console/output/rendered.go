package output

import "io"

// RenderedWriter is implemented by a writer that observes what is
// written to it and needs to tell the output renderer's writes apart
// from everyone else's. RenderedWriter returns the writer the renderer
// writes through instead: same destination, not observed.
//
// The cli package's unrendered-output guard wraps a command's stdout
// with one to find bytes that bypassed the renderer.
type RenderedWriter interface {
	io.Writer
	RenderedWriter() io.Writer
}

// Rendered returns the writer the renderer should write to for w:
// w itself unless it is a [RenderedWriter], in which case the
// writer it hands back, unwrapped through any nesting. Dispatch and
// Render apply it; a caller that drives a Formatter directly may too.
func Rendered(w io.Writer) io.Writer {
	for {
		rw, ok := w.(RenderedWriter)
		if !ok {
			return w
		}
		w = rw.RenderedWriter()
	}
}
