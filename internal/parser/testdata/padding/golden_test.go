package padding

import (
	"bytes"
	"testing"
)

// Only the middle field overrides the default right-space padding.
func TestPaddingWireBytes(t *testing.T) {
	const wire = "A   0007B   "
	msg := Example{First: "A", Second: "7", Third: "B"}
	var buf bytes.Buffer
	if err := msg.Encode(&buf); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wire {
		t.Fatalf("encoded %q, want %q", buf.String(), wire)
	}

	var decoded Example
	if err := decoded.Decode(bytes.NewBufferString(wire)); err != nil {
		t.Fatal(err)
	}
	if decoded != msg {
		t.Fatalf("decoded %+v, want %+v", decoded, msg)
	}
}
