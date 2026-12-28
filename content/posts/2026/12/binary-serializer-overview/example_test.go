package binary_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/kelindar/binary"
)

type reading struct {
	ID      uint32
	Sensor  string
	Active  bool
	Samples []uint16
}

func TestBlogOverview(t *testing.T) {
	input := reading{ID: 42, Sensor: "room", Active: true, Samples: []uint16{21, 22, 23}}
	data, err := binary.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var out reading
	if err := binary.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(input, out) {
		t.Fatalf("wrong binary round trip: %+v", out)
	}

	j, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var jout reading
	if err := json.Unmarshal(j, &jout); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(input, jout) {
		t.Fatalf("wrong JSON round trip: %+v", jout)
	}

	var buf bytes.Buffer
	if err := binary.MarshalTo(input, &buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, buf.Bytes()) {
		t.Fatal("stream differs")
	}
	fmt.Printf("binary=%d bytes (%x)\nJSON=%d bytes (%s)\n", len(data), data, len(j), j)

	// Same wire types in another order decode without a schema mismatch error.
	type pair struct{ Left, Right string }
	wire, err := binary.Marshal(pair{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	var swapped struct{ Right, Left string }
	if err := binary.Unmarshal(wire, &swapped); err != nil {
		t.Fatal(err)
	}
	if swapped.Left != "b" || swapped.Right != "a" {
		t.Fatalf("not swapped: %+v", swapped)
	}
	fmt.Printf("reordered fields: Left=%q Right=%q\n", swapped.Left, swapped.Right)
}
