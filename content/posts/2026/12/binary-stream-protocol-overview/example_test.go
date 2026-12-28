package iostream_test

import (
	"bufio"
	"bytes"
	"fmt"
	"testing"

	"github.com/kelindar/iostream"
)

type countedBuffer struct {
	bytes.Buffer
	writes int
}

func (b *countedBuffer) Write(p []byte) (int, error) {
	b.writes++
	return b.Buffer.Write(p)
}

func writeMessage(w *iostream.Writer, id uint16, text string) error {
	if err := w.WriteUint8(1); err != nil {
		return err
	}
	if err := w.WriteUint16(id); err != nil {
		return err
	}
	return w.WriteString(text)
}

func TestBlogStreamOverview(t *testing.T) {
	var raw, buffered countedBuffer
	out := iostream.NewWriter(&raw)
	buf := iostream.NewWriter(bufio.NewWriter(&buffered))
	for _, w := range []*iostream.Writer{out, buf} {
		if err := writeMessage(w, 42, "hi"); err != nil {
			t.Fatal(err)
		}
		if err := writeMessage(w, 43, "hello"); err != nil {
			t.Fatal(err)
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		if w.Offset() != 15 {
			t.Fatalf("wrong writer offset: %d", w.Offset())
		}
	}
	if !bytes.Equal(raw.Bytes(), buffered.Bytes()) || raw.writes != 8 || buffered.writes != 1 {
		t.Fatalf("unexpected writes: %d vs %d", raw.writes, buffered.writes)
	}
	fmt.Printf("payload=%d bytes (%x), raw writes=%d, buffered writes=%d\n", raw.Len(), raw.Bytes(), raw.writes, buffered.writes)

	r := iostream.NewReader(bytes.NewReader(raw.Bytes()))
	for i, text := range []string{"hi", "hello"} {
		kind, err := r.ReadUint8()
		if err != nil || kind != 1 {
			t.Fatalf("kind=%d err=%v", kind, err)
		}
		id, err := r.ReadUint16()
		if err != nil || id != uint16(42+i) {
			t.Fatalf("id=%d err=%v", id, err)
		}
		got, err := r.ReadString()
		if err != nil || got != text {
			t.Fatalf("text=%q err=%v", got, err)
		}
		fmt.Printf("id=%d text=%q offset=%d\n", id, got, r.Offset())
	}
	if r.Offset() != 15 {
		t.Fatal("unexpected reader offset")
	}
}
