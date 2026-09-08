// Package qrcode renders the activation payload of a student's QR code into a
// module matrix the portal can draw and print.
//
// It implements ISO/IEC 18004 byte mode at error-correction level M (≈15%
// recovery, the usual choice for printed codes) for versions 1–10, which covers
// any activation URL comfortably. It is written by hand rather than pulled in as
// a dependency so the API keeps building in network-restricted environments.
package qrcode

import (
	"errors"
	"fmt"
)

// maxVersion caps the symbol size we generate: version 10 holds 213 bytes at
// level M, far more than an activation URL needs.
const maxVersion = 10

// eccPerBlock / blockCount are the level-M error-correction parameters from the
// standard's table 13-22, for versions 1..10. Everything else (raw capacity,
// block split, alignment positions) is derived, so there is only one place
// where a wrong constant could hide.
var eccPerBlock = [maxVersion + 1]int{0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26}
var blockCount = [maxVersion + 1]int{0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5}

// ErrTooLong is returned when the payload does not fit in a version-10 symbol.
var ErrTooLong = errors.New("qrcode: payload too long")

// Code is a rendered QR symbol: a Size×Size grid where true means a dark module.
type Code struct {
	Size    int
	Version int
	mask    int // kept for tests, which unmask the symbol to read it back
	modules []bool
}

// Dark reports whether the module at (x, y) is dark. Out-of-range coordinates
// read as light, which keeps quiet-zone rendering branch-free.
func (c *Code) Dark(x, y int) bool {
	if x < 0 || y < 0 || x >= c.Size || y >= c.Size {
		return false
	}
	return c.modules[y*c.Size+x]
}

// Rows renders the symbol as one "0"/"1" string per row — the compact form the
// API hands to the portal, which draws it as SVG rectangles.
func (c *Code) Rows() []string {
	out := make([]string, c.Size)
	for y := 0; y < c.Size; y++ {
		row := make([]byte, c.Size)
		for x := 0; x < c.Size; x++ {
			row[x] = '0'
			if c.Dark(x, y) {
				row[x] = '1'
			}
		}
		out[y] = string(row)
	}
	return out
}

// Encode renders text as a QR symbol at error-correction level M.
func Encode(text string) (*Code, error) {
	data := []byte(text)
	version, err := smallestVersion(len(data))
	if err != nil {
		return nil, err
	}
	codewords := addEccAndInterleave(version, encodeSegment(version, data))

	m := newMatrix(version)
	m.drawFunctionPatterns()
	m.drawCodewords(codewords)

	// Try every mask and keep the one the standard's penalty rules like best.
	best, bestPenalty := 0, -1
	for mask := 0; mask < 8; mask++ {
		m.applyMask(mask)
		m.drawFormatBits(mask)
		if p := m.penalty(); bestPenalty < 0 || p < bestPenalty {
			best, bestPenalty = mask, p
		}
		m.applyMask(mask) // XOR is its own inverse
	}
	m.applyMask(best)
	m.drawFormatBits(best)

	return &Code{Size: m.size, Version: version, mask: best, modules: m.modules}, nil
}

// ---- capacity ---------------------------------------------------------------

// rawDataModules is the number of modules available for data and ECC, before
// the block split (ISO/IEC 18004 table 1, expressed as the standard's formula).
func rawDataModules(version int) int {
	result := (16*version+128)*version + 64
	if version >= 2 {
		numAlign := version/7 + 2
		result -= (25*numAlign-10)*numAlign - 55
		if version >= 7 {
			result -= 36 // two 6×3 version-information blocks
		}
	}
	return result
}

// dataCapacity is the number of data codewords (bytes) a version holds at M.
func dataCapacity(version int) int {
	return rawDataModules(version)/8 - eccPerBlock[version]*blockCount[version]
}

// byteCapacity subtracts the byte-mode header: 4 mode bits plus the character
// count (8 bits up to version 9, 16 bits from version 10).
func byteCapacity(version int) int {
	header := 4 + charCountBits(version)
	return (dataCapacity(version)*8 - header) / 8
}

func charCountBits(version int) int {
	if version <= 9 {
		return 8
	}
	return 16
}

func smallestVersion(length int) (int, error) {
	for v := 1; v <= maxVersion; v++ {
		if length <= byteCapacity(v) {
			return v, nil
		}
	}
	return 0, fmt.Errorf("%w: %d bytes exceeds %d", ErrTooLong, length, byteCapacity(maxVersion))
}

// ---- bit stream -------------------------------------------------------------

type bitBuffer struct {
	bits []bool
}

func (b *bitBuffer) append(value, length int) {
	for i := length - 1; i >= 0; i-- {
		b.bits = append(b.bits, (value>>uint(i))&1 == 1)
	}
}

// encodeSegment builds the padded data codewords for a byte-mode segment.
func encodeSegment(version int, data []byte) []byte {
	capacityBits := dataCapacity(version) * 8

	var bb bitBuffer
	bb.append(0b0100, 4) // byte mode
	bb.append(len(data), charCountBits(version))
	for _, b := range data {
		bb.append(int(b), 8)
	}

	// Terminator (up to four zero bits), then pad to a whole byte.
	for i := 0; i < 4 && len(bb.bits) < capacityBits; i++ {
		bb.bits = append(bb.bits, false)
	}
	for len(bb.bits)%8 != 0 {
		bb.bits = append(bb.bits, false)
	}

	out := make([]byte, 0, capacityBits/8)
	for i := 0; i < len(bb.bits); i += 8 {
		var v byte
		for j := 0; j < 8; j++ {
			v <<= 1
			if bb.bits[i+j] {
				v |= 1
			}
		}
		out = append(out, v)
	}
	// Alternating pad bytes fill the rest, as the standard prescribes.
	for i := 0; len(out) < capacityBits/8; i++ {
		if i%2 == 0 {
			out = append(out, 0xEC)
		} else {
			out = append(out, 0x11)
		}
	}
	return out
}

// ---- Reed-Solomon -----------------------------------------------------------

// gfMul multiplies in GF(256) with the QR primitive polynomial x^8+x^4+x^3+x^2+1.
func gfMul(a, b byte) byte {
	var result byte
	for i := 7; i >= 0; i-- {
		result = byte((int(result) << 1) ^ ((int(result) >> 7) * 0x11D))
		result ^= byte((int(b) >> uint(i) & 1) * int(a))
	}
	return result
}

// rsDivisor returns the generator polynomial of the given degree.
func rsDivisor(degree int) []byte {
	result := make([]byte, degree)
	result[degree-1] = 1 // start with the monomial x^0
	root := byte(1)
	for i := 0; i < degree; i++ {
		for j := 0; j < degree; j++ {
			result[j] = gfMul(result[j], root)
			if j+1 < degree {
				result[j] ^= result[j+1]
			}
		}
		root = gfMul(root, 0x02)
	}
	return result
}

// rsRemainder computes the ECC codewords for one block.
func rsRemainder(data, divisor []byte) []byte {
	result := make([]byte, len(divisor))
	for _, b := range data {
		factor := b ^ result[0]
		copy(result, result[1:])
		result[len(result)-1] = 0
		for i, d := range divisor {
			result[i] ^= gfMul(d, factor)
		}
	}
	return result
}

// addEccAndInterleave splits the data into blocks, appends each block's ECC and
// interleaves everything into the final codeword sequence.
func addEccAndInterleave(version int, data []byte) []byte {
	numBlocks := blockCount[version]
	blockEccLen := eccPerBlock[version]
	rawCodewords := rawDataModules(version) / 8
	numShortBlocks := numBlocks - rawCodewords%numBlocks
	shortBlockLen := rawCodewords / numBlocks

	blocks := make([][]byte, numBlocks)
	divisor := rsDivisor(blockEccLen)
	for i, k := 0, 0; i < numBlocks; i++ {
		dataLen := shortBlockLen - blockEccLen
		if i >= numShortBlocks {
			dataLen++ // the longer blocks carry one extra data codeword
		}
		dat := data[k : k+dataLen]
		k += dataLen
		block := make([]byte, 0, shortBlockLen+1)
		block = append(block, dat...)
		if i < numShortBlocks {
			block = append(block, 0) // padding keeps the interleave loop uniform
		}
		blocks[i] = append(block, rsRemainder(dat, divisor)...)
	}

	result := make([]byte, 0, rawCodewords)
	for i := range blocks[0] {
		for j, block := range blocks {
			// Skip the padding byte the short blocks carry.
			if i != shortBlockLen-blockEccLen || j >= numShortBlocks {
				result = append(result, block[i])
			}
		}
	}
	return result
}

// ---- matrix -----------------------------------------------------------------

type matrix struct {
	size     int
	version  int
	modules  []bool
	function []bool // true where a function pattern owns the module
}

func newMatrix(version int) *matrix {
	size := version*4 + 17
	return &matrix{
		size:     size,
		version:  version,
		modules:  make([]bool, size*size),
		function: make([]bool, size*size),
	}
}

func (m *matrix) at(x, y int) bool     { return m.modules[y*m.size+x] }
func (m *matrix) isFunc(x, y int) bool { return m.function[y*m.size+x] }

func (m *matrix) set(x, y int, dark bool) {
	m.modules[y*m.size+x] = dark
}

func (m *matrix) setFunction(x, y int, dark bool) {
	if x < 0 || y < 0 || x >= m.size || y >= m.size {
		return
	}
	m.set(x, y, dark)
	m.function[y*m.size+x] = true
}

func (m *matrix) drawFunctionPatterns() {
	// Timing patterns run between the finders on row 6 and column 6.
	for i := 0; i < m.size; i++ {
		m.setFunction(6, i, i%2 == 0)
		m.setFunction(i, 6, i%2 == 0)
	}
	m.drawFinder(3, 3)
	m.drawFinder(m.size-4, 3)
	m.drawFinder(3, m.size-4)

	pos := alignmentPositions(m.version)
	for i, x := range pos {
		for j, y := range pos {
			// The three finder corners have no alignment pattern.
			if (i == 0 && j == 0) || (i == 0 && j == len(pos)-1) || (i == len(pos)-1 && j == 0) {
				continue
			}
			m.drawAlignment(x, y)
		}
	}

	m.drawFormatBits(0) // placeholder; rewritten once the mask is chosen
	m.drawVersionBits()
}

// drawFinder paints a 7×7 finder plus its light separator, centred on (x, y).
func (m *matrix) drawFinder(x, y int) {
	for dy := -4; dy <= 4; dy++ {
		for dx := -4; dx <= 4; dx++ {
			dist := chebyshev(dx, dy)
			m.setFunction(x+dx, y+dy, dist != 2 && dist != 4)
		}
	}
}

func (m *matrix) drawAlignment(x, y int) {
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			m.setFunction(x+dx, y+dy, chebyshev(dx, dy) != 1)
		}
	}
}

func chebyshev(dx, dy int) int {
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

// alignmentPositions returns the row/column centres of the alignment patterns.
func alignmentPositions(version int) []int {
	if version == 1 {
		return nil
	}
	numAlign := version/7 + 2
	step := (version*4 + numAlign*2 + 1) / (numAlign*2 - 2) * 2
	result := make([]int, numAlign)
	result[0] = 6
	for i, p := numAlign-1, version*4+10; i >= 1; i, p = i-1, p-step {
		result[i] = p
	}
	return result
}

// drawFormatBits writes the 15-bit BCH-protected format information (level M
// plus the mask) into its two copies.
func (m *matrix) drawFormatBits(mask int) {
	bits := formatBits(mask)
	for i := 0; i <= 5; i++ {
		m.setFunction(8, i, getBit(bits, i))
	}
	m.setFunction(8, 7, getBit(bits, 6))
	m.setFunction(8, 8, getBit(bits, 7))
	m.setFunction(7, 8, getBit(bits, 8))
	for i := 9; i < 15; i++ {
		m.setFunction(14-i, 8, getBit(bits, i))
	}
	for i := 0; i < 8; i++ {
		m.setFunction(m.size-1-i, 8, getBit(bits, i))
	}
	for i := 8; i < 15; i++ {
		m.setFunction(8, m.size-15+i, getBit(bits, i))
	}
	m.setFunction(8, m.size-8, true) // the always-dark module
}

// formatBits builds the format information word for level M and a mask.
func formatBits(mask int) int {
	const levelM = 0b00
	data := levelM<<3 | mask
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	return (data<<10 | rem) ^ 0x5412
}

// drawVersionBits writes the 18-bit version information, present from version 7.
func (m *matrix) drawVersionBits() {
	if m.version < 7 {
		return
	}
	rem := m.version
	for i := 0; i < 12; i++ {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	bits := m.version<<12 | rem
	for i := 0; i < 18; i++ {
		bit := getBit(bits, i)
		a, b := m.size-11+i%3, i/3
		m.setFunction(a, b, bit)
		m.setFunction(b, a, bit)
	}
}

func getBit(value, index int) bool { return (value>>uint(index))&1 == 1 }

// drawCodewords lays the codeword bits out in the standard's zigzag: upward and
// downward through two-module-wide columns, right to left, skipping the vertical
// timing column and every function module.
func (m *matrix) drawCodewords(data []byte) {
	i := 0
	for right := m.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5 // the timing column is not part of any column pair
		}
		for vert := 0; vert < m.size; vert++ {
			for j := 0; j < 2; j++ {
				x := right - j
				upward := ((right + 1) & 2) == 0
				y := vert
				if upward {
					y = m.size - 1 - vert
				}
				if !m.isFunc(x, y) && i < len(data)*8 {
					m.set(x, y, getBit(int(data[i>>3]), 7-(i&7)))
					i++
				}
			}
		}
	}
}

// applyMask XORs the mask pattern over the data modules. Applying it twice
// restores the previous state, which is how mask selection trials work.
func (m *matrix) applyMask(mask int) {
	for y := 0; y < m.size; y++ {
		for x := 0; x < m.size; x++ {
			if m.isFunc(x, y) {
				continue
			}
			var invert bool
			switch mask {
			case 0:
				invert = (x+y)%2 == 0
			case 1:
				invert = y%2 == 0
			case 2:
				invert = x%3 == 0
			case 3:
				invert = (x+y)%3 == 0
			case 4:
				invert = (x/3+y/2)%2 == 0
			case 5:
				invert = x*y%2+x*y%3 == 0
			case 6:
				invert = (x*y%2+x*y%3)%2 == 0
			case 7:
				invert = ((x+y)%2+x*y%3)%2 == 0
			}
			if invert {
				m.set(x, y, !m.at(x, y))
			}
		}
	}
}

// penalty scores a masked symbol with the standard's four rules; the mask with
// the lowest score is the one that scans most reliably.
func (m *matrix) penalty() int {
	const (
		p1 = 3
		p2 = 3
		p3 = 40
		p4 = 10
	)
	result := 0

	// Rule 1: runs of five or more same-coloured modules in a row or column.
	for y := 0; y < m.size; y++ {
		result += lineRunPenalty(m, y, true)
	}
	for x := 0; x < m.size; x++ {
		result += lineRunPenalty(m, x, false)
	}

	// Rule 2: 2×2 blocks of one colour.
	for y := 0; y < m.size-1; y++ {
		for x := 0; x < m.size-1; x++ {
			c := m.at(x, y)
			if c == m.at(x+1, y) && c == m.at(x, y+1) && c == m.at(x+1, y+1) {
				result += p2
			}
		}
	}

	// Rule 3: finder-like 1:1:3:1:1 patterns with a light run beside them.
	for y := 0; y < m.size; y++ {
		for x := 0; x < m.size; x++ {
			if matchesFinderLike(m, x, y, true) {
				result += p3
			}
			if matchesFinderLike(m, x, y, false) {
				result += p3
			}
		}
	}

	// Rule 4: overall imbalance between dark and light modules.
	dark := 0
	for _, v := range m.modules {
		if v {
			dark++
		}
	}
	total := m.size * m.size
	deviation := abs(dark*100-total*50) * 20 / total // = |ratio-50| in 5% steps
	result += deviation / 100 * p4

	return result
}

func lineRunPenalty(m *matrix, line int, horizontal bool) int {
	result, runLength := 0, 1
	prev := readLine(m, line, 0, horizontal)
	for i := 1; i < m.size; i++ {
		cur := readLine(m, line, i, horizontal)
		if cur == prev {
			runLength++
			if runLength == 5 {
				result += 3
			} else if runLength > 5 {
				result++
			}
			continue
		}
		prev, runLength = cur, 1
	}
	return result
}

func readLine(m *matrix, line, i int, horizontal bool) bool {
	if horizontal {
		return m.at(i, line)
	}
	return m.at(line, i)
}

// finderLike is the 11-module signature rule 3 looks for: the finder's
// 1:1:3:1:1 ratio preceded or followed by four light modules.
var finderLike = [11]bool{true, false, true, true, true, false, true, false, false, false, false}

func matchesFinderLike(m *matrix, x, y int, horizontal bool) bool {
	if horizontal && x+11 > m.size {
		return false
	}
	if !horizontal && y+11 > m.size {
		return false
	}
	forward, backward := true, true
	for i := 0; i < 11; i++ {
		var v bool
		if horizontal {
			v = m.at(x+i, y)
		} else {
			v = m.at(x, y+i)
		}
		if v != finderLike[i] {
			forward = false
		}
		if v != finderLike[10-i] {
			backward = false
		}
	}
	return forward || backward
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
