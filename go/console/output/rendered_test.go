package output_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"hop.top/kit/go/console/output"
)

type wrapW struct {
	io.Writer
	inner io.Writer
}

func (w wrapW) RenderedWriter() io.Writer { return w.inner }

func TestRendered_UnwrapsNestedAndPassesPlain(t *testing.T) {
	var buf bytes.Buffer
	assert.Same(t, &buf, output.Rendered(&buf))
	nested := wrapW{Writer: io.Discard, inner: wrapW{Writer: io.Discard, inner: &buf}}
	assert.Same(t, &buf, output.Rendered(nested))
}
