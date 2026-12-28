// Reproduction commands and the exact source revision are in evidence.txt.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"

	"github.com/kelindar/iostream"
)

const kind = 0x1234
const id = 0xa1b2c3d4

// A deterministic stream that delivers at most one byte per call.
type fragment struct {
	io.Reader
	reads int
}

func (f *fragment) Read(p []byte) (int, error) {
	f.reads++
	if len(p) > 1 {
		p = p[:1]
	}
	return f.Reader.Read(p)
}

func decode(src io.Reader, wantErr error, wantOffset int64) string {
	r := iostream.NewReader(src)
	k, err := r.ReadUint16()
	if err != nil || k != kind {
		log.Fatalf("incorrect kind: %x: %v", k, err)
	}
	v, err := r.ReadUint32()
	if !errors.Is(err, wantErr) || r.Offset() != wantOffset {
		log.Fatalf("unexpected value/error/offset: %x %v %d", v, err, r.Offset())
	}
	if err == nil && v != id {
		log.Fatal("incorrect ID")
	}
	if err != nil {
		return fmt.Sprintf("kind=0x%04x error=%v offset=%d", k, err, r.Offset())
	}
	return fmt.Sprintf("kind=0x%04x id=0x%08x offset=%d", k, v, r.Offset())
}

func main() {
	var wire bytes.Buffer
	w := iostream.NewWriter(&wire)
	if err := w.WriteUint16(kind); err != nil {
		log.Fatal(err)
	}
	if err := w.WriteUint32(id); err != nil {
		log.Fatal(err)
	}
	data := wire.Bytes()
	want := []byte{0x34, 0x12, 0xd4, 0xc3, 0xb2, 0xa1}
	if !bytes.Equal(data, want) || w.Offset() != 6 {
		log.Fatal("incorrect encoding")
	}
	fmt.Printf("wire: % x (%d bytes)\n", data, w.Offset())

	slow := &fragment{Reader: bytes.NewReader(data)}
	fmt.Printf("complete stream: %s source_reads=%d\n", decode(slow, nil, 6), slow.reads)
	if slow.reads != 6 {
		log.Fatal("expected one read per byte")
	}

	slow = &fragment{Reader: bytes.NewReader(data[:5])}
	fmt.Printf("short stream: %s\n", decode(slow, io.ErrUnexpectedEOF, 5))
	fmt.Printf("short bytes.Buffer: %s\n", decode(bytes.NewBuffer(data[:5]), io.EOF, 2))

	raw := iostream.NewReader(&fragment{Reader: bytes.NewReader(data)})
	var buf [4]byte
	n, err := raw.Read(buf[:])
	if n != 1 || err != nil {
		log.Fatal("unexpected raw read")
	}
	fmt.Printf("raw Read into four bytes: n=%d error=%v offset=%d\n", n, err, raw.Offset())
}
