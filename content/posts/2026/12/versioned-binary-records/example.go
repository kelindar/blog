package main

import (
	"bytes"
	"errors"
	"fmt"
	"log"

	"github.com/kelindar/binary"
)

type NoteV1 struct {
	Title string
}

type NoteV2 struct {
	Title string
	Body  string
}

type Notes struct {
	V1 *NoteV1 `binary:"1,union"`
	V2 *NoteV2 `binary:"2,union"`
}

type OldNotes struct {
	V1 *NoteV1 `binary:"1,union"`
}

type OldPlain struct {
	Title    string
	Sequence uint64
}

type NewPlain struct {
	Title    string
	Body     string
	Sequence uint64
}

type Record struct {
	Note     Notes
	Sequence uint64
}

type OldRecord struct {
	Note     OldNotes
	Sequence uint64
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func marshal(v any) []byte {
	data, err := binary.Marshal(v)
	must(err)
	return data
}

func check(ok bool, message string) {
	if !ok {
		log.Fatal(message)
	}
}

func wire(label string, data, want []byte) {
	check(bytes.Equal(data, want), fmt.Sprintf("%s bytes: got %x, want %x", label, data, want))
	fmt.Printf("%s (%d bytes): % x\n", label, len(data), data)
}

func main() {
	plainV1 := marshal(OldPlain{Title: "hi", Sequence: 7})
	plainV2 := marshal(NewPlain{Title: "hi", Body: "world", Sequence: 7})
	wire("plain v1", plainV1, []byte{2, 'h', 'i', 7})
	wire("plain v2", plainV2, []byte{2, 'h', 'i', 5, 'w', 'o', 'r', 'l', 'd', 7})

	var wrong OldPlain
	must(binary.Unmarshal(plainV2, &wrong))
	check(wrong.Title == "hi" && wrong.Sequence == 5, "old sequential reader mismatch")
	fmt.Printf("old sequential reader: title=%q sequence=%d\n", wrong.Title, wrong.Sequence)

	v1 := marshal(Record{Note: Notes{V1: &NoteV1{Title: "hi"}}, Sequence: 7})
	v2 := marshal(Record{Note: Notes{V2: &NoteV2{Title: "hi", Body: "world"}}, Sequence: 7})
	wire("tagged v1", v1, []byte{1, 3, 2, 'h', 'i', 7})
	wire("tagged v2", v2, []byte{2, 9, 2, 'h', 'i', 5, 'w', 'o', 'r', 'l', 'd', 7})

	// Decode into an old reader. A previously used arm must not survive
	// the unknown tag.
	old := OldRecord{Note: OldNotes{V1: &NoteV1{Title: "stale"}}}
	must(binary.Unmarshal(v2, &old))
	check(old.Note.V1 == nil && old.Sequence == 7, "old tagged reader lost alignment or retained stale note")
	fmt.Printf("old tagged reader: v1=%v sequence=%d\n", old.Note.V1, old.Sequence)

	// The new reader can still read V1 and explicitly migrate it.
	var current Record
	must(binary.Unmarshal(v1, &current))
	check(current.Note.V1 != nil && current.Note.V1.Title == "hi" && current.Note.V2 == nil && current.Sequence == 7, "new reader failed to read v1")
	fmt.Printf("new reader, old format: title=%q sequence=%d\n", current.Note.V1.Title, current.Sequence)

	must(binary.Unmarshal(v2, &current))
	check(current.Note.V2 != nil && current.Note.V2.Title == "hi" && current.Note.V2.Body == "world" && current.Note.V1 == nil && current.Sequence == 7, "new reader failed to read v2")
	fmt.Printf("new reader, new format: title=%q body=%q sequence=%d\n", current.Note.V2.Title, current.Note.V2.Body, current.Sequence)

	// The same contract holds for streamed records: the unknown first
	// note doesn't prevent an old reader from decoding the second one.
	stream := binary.NewDecoder(bytes.NewReader(append(append([]byte(nil), v2...), v1...)))
	var next OldRecord
	must(stream.Decode(&next))
	check(next.Note.V1 == nil && next.Sequence == 7, "stream lost alignment")
	must(stream.Decode(&next))
	check(next.Note.V1 != nil && next.Note.V1.Title == "hi" && next.Sequence == 7, "stream failed to read following record")
	fmt.Println("stream: unknown note skipped, following note decoded")

	_, err := binary.Marshal(Notes{V1: &NoteV1{}, V2: &NoteV2{}})
	check(errors.Is(err, binary.ErrMultipleArms), "expected multiple-arm rejection")
	wire("empty union", marshal(Notes{}), []byte{0, 0})
}
