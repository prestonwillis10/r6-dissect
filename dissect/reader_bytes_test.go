package dissect

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// ledger #57 (PR #53 candidate 15): a read that ends exactly on the last byte is not EOF.
func TestReader_BytesEndingOnLastByte(t *testing.T) {
	r := &Reader{b: []byte{1, 2, 3, 4}}
	b, err := r.Bytes(4)
	if err != nil || !bytes.Equal(b, []byte{1, 2, 3, 4}) {
		t.Fatalf("Bytes(4) = %v, %v; want [1 2 3 4], nil", b, err)
	}
	if _, err := r.Bytes(1); !errors.Is(err, io.EOF) {
		t.Fatalf("Bytes past the end: got %v, want io.EOF", err)
	}
	r = &Reader{b: []byte{1, 2, 3, 4}}
	if _, err := r.Bytes(5); !errors.Is(err, io.EOF) {
		t.Fatalf("Bytes(5) on 4 bytes: got %v, want io.EOF", err)
	}
}
