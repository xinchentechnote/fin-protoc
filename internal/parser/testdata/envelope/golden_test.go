package envelope

import (
	"bytes"
	"reflect"
	"testing"
)

func TestEnvelopeWire(t *testing.T) {
	// The little-endian length covers only the body, excluding Kind.
	for _, tc := range []struct {
		msg  Envelope
		wire []byte
	}{
		{Envelope{Kind: 10, Body: &Trade{Price: 0x01020304}}, []byte{4, 0, 10, 4, 3, 2, 1}},
		{Envelope{Kind: 42, Body: &Trade{Price: 0x01020304}}, []byte{4, 0, 42, 4, 3, 2, 1}},
		{Envelope{Kind: 255, Body: &Cancel{Code: 7}}, []byte{1, 0, 255, 7}},
	} {
		var buf bytes.Buffer
		if err := tc.msg.Encode(&buf); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(buf.Bytes(), tc.wire) {
			t.Fatalf("encoded % x, want % x", buf.Bytes(), tc.wire)
		}
		var decoded Envelope
		if err := decoded.Decode(bytes.NewBuffer(tc.wire)); err != nil {
			t.Fatal(err)
		}
		if decoded.Length != uint16(len(tc.wire)-3) || !reflect.DeepEqual(decoded, tc.msg) {
			t.Fatalf("decoded %+v, want %+v", decoded, tc.msg)
		}
	}
}

func TestListBlockWire(t *testing.T) {
	// Six bytes of payload include the two-byte count.
	wire := []byte{6, 0, 2, 0, 2, 1, 4, 3}
	msg := ListBlock{Payload: []uint16{0x0102, 0x0304}}
	var buf bytes.Buffer
	if err := msg.Encode(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), wire) {
		t.Fatalf("encoded % x, want % x", buf.Bytes(), wire)
	}
	var decoded ListBlock
	if err := decoded.Decode(bytes.NewBuffer(wire)); err != nil {
		t.Fatal(err)
	}
	if decoded.Length != 6 || !reflect.DeepEqual(decoded.Payload, msg.Payload) {
		t.Fatalf("unexpected list: %+v", decoded)
	}
	if err := decoded.Decode(bytes.NewBuffer(wire[:7])); err == nil {
		t.Fatal("accepted truncated list")
	}
	for _, n := range []int{16383, 65536} {
		// First the signed length overflows, then the unsigned count.
		buf.Reset()
		msg.Payload = make([]uint16, n)
		if err := msg.Encode(&buf); err == nil {
			t.Fatalf("accepted %d elements", n)
		}
	}
}
