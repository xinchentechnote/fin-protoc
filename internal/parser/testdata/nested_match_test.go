package nested

import (
	"bytes"
	"reflect"
	"testing"
)

func TestNestedMatchWire(t *testing.T) {
	// The Lua dissector checks these same bytes, including the list and tail.
	wire := []byte{5, 0, 7, 0, 4, 3, 2, 1, 9, 2, 0, 10, 0, 0, 0, 11, 0, 0, 0, 12}
	msg := NestedFrame{
		Kind:   5,
		Body:   &NestedGroup{Code: 7, Body: &NestedTrade{Price: 0x01020304}, Flags: 9},
		Trades: []*NestedTrade{{Price: 10}, {Price: 11}},
		Tail:   12,
	}
	var buf bytes.Buffer
	if err := msg.Encode(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), wire) {
		t.Fatalf("encoded % x, want % x", buf.Bytes(), wire)
	}
	var decoded NestedFrame
	input := bytes.NewBuffer(wire)
	if err := decoded.Decode(input); err != nil {
		t.Fatal(err)
	}
	if input.Len() != 0 || !reflect.DeepEqual(decoded, msg) {
		t.Fatalf("decoded %+v with %d bytes left, want %+v", decoded, input.Len(), msg)
	}
	for end := range wire {
		var partial NestedFrame
		if err := partial.Decode(bytes.NewBuffer(wire[:end])); err == nil {
			t.Fatalf("accepted truncated frame of %d bytes", end)
		}
	}
}

func TestObjectListCountBounds(t *testing.T) {
	msg := NestedFrame{Kind: 5, Body: &NestedGroup{Code: 7, Body: &NestedTrade{}}}
	var buf bytes.Buffer
	if err := msg.Encode(&buf); err != nil {
		t.Fatal(err)
	}
	var decoded NestedFrame
	if err := decoded.Decode(&buf); err != nil || len(decoded.Trades) != 0 || buf.Len() != 0 {
		t.Fatalf("empty list decoded as %+v, err %v", decoded, err)
	}
	msg.Trades = []*NestedTrade{nil}
	if err := msg.Encode(&buf); err == nil {
		t.Fatal("accepted nil object")
	}
	buf.Reset()
	msg.Trades = make([]*NestedTrade, 1<<16)
	for i := range msg.Trades {
		msg.Trades[i] = &NestedTrade{}
	}
	if err := msg.Encode(&buf); err == nil {
		t.Fatal("accepted a list longer than its u16 count")
	}
}
