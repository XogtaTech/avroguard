package avroguard

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"
)

// endlessEmptyBlocks serves a header and then empty blocks (count 0) forever,
// or until cap bytes, so a reader that never stops shows up as bytes consumed
// rather than as a hung test.
type endlessEmptyBlocks struct {
	head     []byte
	blk      []byte
	consumed int64
	cap      int64
}

func (e *endlessEmptyBlocks) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if e.consumed >= e.cap {
			if n == 0 {
				return 0, io.EOF
			}
			break
		}
		var src []byte
		if e.consumed < int64(len(e.head)) {
			src = e.head[e.consumed:]
		} else {
			off := (e.consumed - int64(len(e.head))) % int64(len(e.blk))
			src = e.blk[off:]
		}
		c := copy(p[n:], src)
		n += c
		e.consumed += int64(c)
	}
	return n, nil
}

// An endless run of empty blocks never yields a record, so HasNext used to
// keep reading: 79.6 MB consumed in two seconds in the pentest. It must stop
// with a limit error after a bounded number of blocks.
func TestEndlessEmptyBlocksStop(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload []byte
	}{
		{"size zero", nil},
		// Stored bytes that are never decompressed still have to be read.
		{"stored bytes", bytes.Repeat([]byte{0}, 4096)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := &endlessEmptyBlocks{head: header(`"long"`), blk: block(0, tc.payload), cap: 256 << 20}
			done := make(chan error, 1)
			go func() {
				dec, err := NewDecoder(src, Limits{})
				if err != nil {
					done <- err
					return
				}
				defer dec.Close()
				if dec.HasNext() {
					done <- errors.New("HasNext reported a record in a file of empty blocks")
					return
				}
				done <- dec.Error()
			}()
			select {
			case err := <-done:
				if !errors.Is(err, ErrLimit) {
					t.Fatalf("want ErrLimit after a bounded run of empty blocks, got %v (consumed %d bytes)", err, src.consumed)
				}
				// The default cap is 1,024 empty blocks; with 4 KiB each that
				// is ~4 MiB, far short of the 256 MiB the source would give.
				if src.consumed > 8<<20 {
					t.Fatalf("consumed %d bytes before stopping", src.consumed)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("HasNext did not return; %d bytes consumed", src.consumed)
			}
		})
	}
}

// Empty blocks are bytes read all the same: they count toward MaxTotalBytes
// and toward the empty-block cap, however few records the file has.
func TestEmptyBlocksCountTowardFileTotals(t *testing.T) {
	filler := bytes.Repeat([]byte{0}, 1024)
	data := cat(header(`"long"`), block(0, filler), block(0, filler), block(1, []byte{2}))
	if n, err := readAll(t, data, Limits{}); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	wantErr(t, data, Limits{MaxTotalBytes: 1500}, ErrLimit, "bytes")
	wantErr(t, data, Limits{MaxEmptyBlocks: 1}, ErrLimit, "empty blocks")

	// A file of only empty blocks has no records to trip MaxRecords; the
	// empty-block cap is what bounds it.
	var many [][]byte
	many = append(many, header(`"long"`))
	for i := 0; i < 5; i++ {
		many = append(many, block(0, nil))
	}
	wantErr(t, cat(many...), Limits{MaxEmptyBlocks: 4}, ErrLimit, "empty blocks")
	if n, err := readAll(t, cat(many...), Limits{MaxEmptyBlocks: 5}); err != nil || n != 0 {
		t.Fatalf("five empty blocks under a cap of five: n=%d err=%v", n, err)
	}
}

// MaxBlocks bounds the blocks in the file, empty or not.
func TestBlocksAreCounted(t *testing.T) {
	data := cat(header(`"long"`), block(1, []byte{2}), block(1, []byte{4}), block(1, []byte{6}))
	if n, err := readAll(t, data, Limits{MaxBlocks: 3}); err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	wantErr(t, data, Limits{MaxBlocks: 2}, ErrLimit, "blocks")
}
