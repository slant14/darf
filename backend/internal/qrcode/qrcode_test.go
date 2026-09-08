package qrcode

import (
	"strings"
	"testing"
)

func TestEncodeProducesTheSmallestFittingVersion(t *testing.T) {
	cases := []struct {
		length      int
		wantVersion int
	}{
		{1, 1},
		{14, 1}, // version 1-M holds 14 bytes
		{15, 2},
		{26, 2},
		{27, 3},
		{60, 4}, // a typical activation URL
		{100, 6},
	}
	for _, tc := range cases {
		code, err := Encode(strings.Repeat("a", tc.length))
		if err != nil {
			t.Fatalf("Encode(%d bytes): %v", tc.length, err)
		}
		if code.Version != tc.wantVersion {
			t.Errorf("Encode(%d bytes) chose version %d, want %d", tc.length, code.Version, tc.wantVersion)
		}
		if want := code.Version*4 + 17; code.Size != want {
			t.Errorf("version %d size = %d, want %d", code.Version, code.Size, want)
		}
	}
}

func TestEncodeRejectsPayloadsBeyondVersion10(t *testing.T) {
	if _, err := Encode(strings.Repeat("x", byteCapacity(maxVersion)+1)); err == nil {
		t.Fatal("an oversized payload must be rejected, not silently truncated")
	}
	// The boundary itself must still encode.
	if _, err := Encode(strings.Repeat("x", byteCapacity(maxVersion))); err != nil {
		t.Fatalf("the exact capacity should encode: %v", err)
	}
}

// The three finder patterns are what a scanner locks onto first; if any is
// misplaced the symbol is undetectable regardless of the payload.
func TestFinderPatternsAndTimingAreInPlace(t *testing.T) {
	code, err := Encode("https://app.darf.app/activate?code=TESTCODE")
	if err != nil {
		t.Fatal(err)
	}
	corners := [][2]int{{0, 0}, {code.Size - 7, 0}, {0, code.Size - 7}}
	for _, c := range corners {
		ox, oy := c[0], c[1]
		for dy := 0; dy < 7; dy++ {
			for dx := 0; dx < 7; dx++ {
				ring := chebyshev(dx-3, dy-3)
				want := ring != 2
				if got := code.Dark(ox+dx, oy+dy); got != want {
					t.Fatalf("finder at (%d,%d) module (%d,%d) = %v, want %v", ox, oy, dx, dy, got, want)
				}
			}
		}
	}

	// Timing patterns alternate dark/light along row and column 6.
	for i := 8; i < code.Size-8; i++ {
		want := i%2 == 0
		if code.Dark(i, 6) != want || code.Dark(6, i) != want {
			t.Fatalf("timing pattern broken at index %d", i)
		}
	}

	// The module below the top-left format strip is always dark.
	if !code.Dark(8, code.Size-8) {
		t.Error("the always-dark module is missing")
	}
}

// The 15-bit format words are fixed by the standard; a wrong BCH remainder makes
// every symbol unreadable even though it looks fine to the eye.
func TestFormatBitsMatchTheStandard(t *testing.T) {
	// Error-correction level M, masks 0..7 (ISO/IEC 18004 table C.1).
	want := []string{
		"101010000010010",
		"101000100100101",
		"101111001111100",
		"101101101001011",
		"100010111111001",
		"100000011001110",
		"100111110010111",
		"100101010100000",
	}
	for mask, w := range want {
		got := formatBits(mask)
		var b strings.Builder
		for i := 14; i >= 0; i-- {
			if getBit(got, i) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		if b.String() != w {
			t.Errorf("formatBits(mask %d) = %s, want %s", mask, b.String(), w)
		}
	}
}

// Version information is a BCH(18,6) codeword: the low 12 bits are the
// remainder of the version shifted up, so the whole word divides cleanly.
func TestVersionBitsAreValidBCHCodewords(t *testing.T) {
	for version := 7; version <= maxVersion; version++ {
		m := newMatrix(version)
		rem := version
		for i := 0; i < 12; i++ {
			rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
		}
		bits := version<<12 | rem
		if bits>>12 != version {
			t.Fatalf("version %d: top bits carry %d", version, bits>>12)
		}
		check := bits
		for i := 17; i >= 12; i-- {
			if check&(1<<uint(i)) != 0 {
				check ^= 0x1F25 << uint(i-12)
			}
		}
		if check != 0 {
			t.Errorf("version %d: word %018b is not divisible by the generator", version, bits)
		}
		// And the drawn symbol must carry them in both corners.
		m.drawFunctionPatterns()
		for i := 0; i < 18; i++ {
			bit := getBit(bits, i)
			a, b := m.size-11+i%3, i/3
			if m.at(a, b) != bit || m.at(b, a) != bit {
				t.Fatalf("version %d: version bit %d missing from a corner", version, i)
			}
		}
	}
}

// Round-trip: read the codewords back out of the finished symbol by undoing the
// mask and walking the same zigzag a decoder would.
func TestCodewordsCanBeReadBackFromTheSymbol(t *testing.T) {
	const payload = "https://app.darf.app/activate?code=7F3K-9QW2-XM48"
	code, err := Encode(payload)
	if err != nil {
		t.Fatal(err)
	}

	m := newMatrix(code.Version)
	m.drawFunctionPatterns() // rebuild the function-module map
	copy(m.modules, code.modules)
	m.applyMask(code.mask) // XOR is its own inverse

	want := addEccAndInterleave(code.Version, encodeSegment(code.Version, []byte(payload)))
	got := make([]byte, 0, len(want))
	var cur byte
	bits := 0
	for right := m.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < m.size; vert++ {
			for j := 0; j < 2; j++ {
				x := right - j
				y := vert
				if ((right + 1) & 2) == 0 {
					y = m.size - 1 - vert
				}
				if m.isFunc(x, y) || len(got) == len(want) {
					continue
				}
				cur <<= 1
				if m.at(x, y) {
					cur |= 1
				}
				if bits++; bits == 8 {
					got = append(got, cur)
					cur, bits = 0, 0
				}
			}
		}
	}

	if len(got) != len(want) {
		t.Fatalf("read %d codewords, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("codeword %d = %#02x, want %#02x", i, got[i], want[i])
		}
	}
}

// The interleaved stream must always fill the version's raw capacity exactly:
// too few codewords and the tail of the symbol is left blank.
func TestInterleavedStreamFillsTheSymbol(t *testing.T) {
	for version := 1; version <= maxVersion; version++ {
		data := encodeSegment(version, []byte(strings.Repeat("z", byteCapacity(version))))
		if len(data) != dataCapacity(version) {
			t.Fatalf("version %d: %d data codewords, want %d", version, len(data), dataCapacity(version))
		}
		full := addEccAndInterleave(version, data)
		if want := rawDataModules(version) / 8; len(full) != want {
			t.Errorf("version %d: %d total codewords, want %d", version, len(full), want)
		}
	}
}

func TestRowsRenderTheWholeGrid(t *testing.T) {
	code, err := Encode("darf")
	if err != nil {
		t.Fatal(err)
	}
	rows := code.Rows()
	if len(rows) != code.Size {
		t.Fatalf("Rows() returned %d rows, want %d", len(rows), code.Size)
	}
	for y, row := range rows {
		if len(row) != code.Size {
			t.Fatalf("row %d has %d modules, want %d", y, len(row), code.Size)
		}
		for x := 0; x < code.Size; x++ {
			if (row[x] == '1') != code.Dark(x, y) {
				t.Fatalf("row %d column %d disagrees with Dark()", y, x)
			}
		}
	}
}
