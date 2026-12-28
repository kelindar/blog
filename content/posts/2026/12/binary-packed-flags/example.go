// See evidence.txt for the tested dependency and commands.
package main

import (
	"bytes"
	"fmt"
	"io"
	"reflect"

	"github.com/kelindar/binary"
)

type Flags struct {
	A, B, C, D, E, F, G, H bool
}

type PackedFlags Flags

func (f PackedFlags) mask() byte {
	values := [...]bool{f.A, f.B, f.C, f.D, f.E, f.F, f.G, f.H}
	var mask byte
	for i, value := range values {
		if value {
			mask |= 1 << i
		}
	}
	return mask
}

func (f PackedFlags) MarshalBinary() ([]byte, error) {
	return []byte{f.mask()}, nil
}

func (f *PackedFlags) UnmarshalBinary(data []byte) error {
	if len(data) != 1 {
		return fmt.Errorf("flags: want 1 byte, got %d", len(data))
	}
	bit := func(i uint) bool { return data[0]&(1<<i) != 0 }
	*f = PackedFlags{bit(0), bit(1), bit(2), bit(3), bit(4), bit(5), bit(6), bit(7)}
	return nil
}

type StreamFlags Flags

func (*StreamFlags) GetBinaryCodec() binary.Codec { return flagCodec{} }

type flagCodec struct{}

func (flagCodec) EncodeTo(e *binary.Encoder, v reflect.Value) error {
	data := [1]byte{PackedFlags(v.Interface().(StreamFlags)).mask()}
	e.Write(data[:])
	return nil
}

func (flagCodec) DecodeTo(d *binary.Decoder, v reflect.Value) error {
	var data [1]byte
	if _, err := io.ReadFull(d, data[:]); err != nil {
		return err
	}
	var flags PackedFlags
	if err := flags.UnmarshalBinary(data[:]); err != nil {
		return err
	}
	v.Set(reflect.ValueOf(StreamFlags(flags)))
	return nil
}

func main() {
	flags := Flags{A: true, C: true, H: true}
	plain, err := binary.Marshal(flags)
	check(err)
	packed, err := binary.Marshal(PackedFlags(flags))
	check(err)
	stream, err := binary.Marshal(StreamFlags(flags))
	check(err)

	var a Flags
	var b PackedFlags
	var c StreamFlags
	check(binary.Unmarshal(plain, &a))
	check(binary.Unmarshal(packed, &b))
	check(binary.Unmarshal(stream, &c))
	if a != flags || Flags(b) != flags || Flags(c) != flags {
		panic("round trip mismatch")
	}
	if len(plain) != 8 || !bytes.Equal(packed, []byte{1, 0x85}) || !bytes.Equal(stream, []byte{0x85}) {
		panic("unexpected bytes")
	}
	fmt.Printf("plain: % x (%d bytes)\n", plain, len(plain))
	fmt.Printf("MarshalBinary: % x (%d bytes)\n", packed, len(packed))
	fmt.Printf("GetBinaryCodec: % x (%d byte)\n", stream, len(stream))

	// Nested framing must not consume the following ordinary field.
	type Record struct {
		Flags StreamFlags
		Next  uint8
	}
	record := Record{StreamFlags(flags), 7}
	data, err := binary.Marshal(record)
	check(err)
	var decoded Record
	check(binary.Unmarshal(data, &decoded))
	if decoded != record || !bytes.Equal(data, []byte{0x85, 7}) {
		panic("nested round trip mismatch")
	}
	fmt.Printf("nested record: % x (%d bytes)\n", data, len(data))
	if binary.Unmarshal([]byte{0}, &b) == nil || binary.Unmarshal(nil, &c) == nil {
		panic("accepted invalid or missing bytes")
	}
	fmt.Println("invalid packed length and truncated stream rejected")
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
