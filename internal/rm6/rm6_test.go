package rm6

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTripFixtures(t *testing.T) {
	dirs := []string{
		os.Getenv("RMF_RMSCENE_FIXTURES"),
		filepath.Join(os.Getenv("HOME"), "codes", "rmfakecloud-ref", "fixtures", "rmscene"),
	}
	var dir string
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			dir = d
			break
		}
	}
	if dir == "" {
		t.Skip("rmscene fixtures not available")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".rm" {
			continue
		}
		count++
		t.Run(e.Name(), func(t *testing.T) {
			in, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			doc, err := Parse(in)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			out, err := doc.Write()
			if err != nil {
				t.Fatalf("write: %v", err)
			}
			if string(in) != string(out) {
				if len(in) != len(out) {
					t.Fatalf("round trip differs: in %d bytes, out %d bytes", len(in), len(out))
				}
				for i := range in {
					if in[i] != out[i] {
						t.Fatalf("round trip differs at byte %d: in %02x out %02x", i, in[i], out[i])
					}
				}
			}
		})
	}
	if count == 0 {
		t.Fatal("no .rm fixtures found")
	}
}

func TestUnknownBlockAndTrailingBytesPreserved(t *testing.T) {
	// Hand build a tiny v6 file with an unknown block and a known block with
	// trailing bytes, then verify parse+write preserves them.
	e := newEncoder()
	if _, err := e.w.WriteString(HeaderV6); err != nil {
		t.Fatal(err)
	}
	writeBlock := func(typ byte, payload []byte) {
		e.u32(uint32(len(payload)))
		e.u8(0)
		e.u8(1)
		e.u8(2)
		e.u8(typ)
		e.w.Write(payload)
	}
	writeBlock(0x7f, []byte{1, 2, 3, 4})
	// AuthorIds block with trailing bytes 0xaa 0xbb
	child := newEncoder()
	child.varuint(0)
	child.w.Write([]byte{0xaa, 0xbb})
	writeBlock(0x09, child.w.Bytes())
	in := append([]byte(nil), e.w.Bytes()...)
	doc, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Blocks) != 2 {
		t.Fatalf("got %d blocks", len(doc.Blocks))
	}
	if _, ok := doc.Blocks[0].(*RawBlock); !ok {
		t.Fatalf("first block is %T, want RawBlock", doc.Blocks[0])
	}
	if string(doc.Blocks[1].HeaderPtr().Extra) != string([]byte{0xaa, 0xbb}) {
		t.Fatalf("extra bytes lost: %x", doc.Blocks[1].HeaderPtr().Extra)
	}
	out, err := doc.Write()
	if err != nil {
		t.Fatal(err)
	}
	if string(in) != string(out) {
		t.Fatalf("round trip differs")
	}
}

func TestBadHeader(t *testing.T) {
	if _, err := Parse([]byte("reMarkable .lines file, version=5          ")); err != ErrBadHeader {
		t.Fatalf("got %v, want ErrBadHeader", err)
	}
}
