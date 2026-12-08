package sso

import (
	"errors"
	"strings"
)

// QR draws text as a QR code (ISO/IEC 18004: byte mode, error correction
// level M, versions 1 to 10, up to 213 bytes): an otpauth:// address for an
// authenticator app to scan. It answers the rows, top to bottom, "1" a dark
// module and "0" a light one, without the quiet zone around it.
func QR(text string) ([]string, error) {
	data := []byte(text)
	v := 0
	for i := 1; i <= 10; i++ {
		if 4+countBits(i)+8*len(data) <= qrM[i].data()*8 {
			v = i
			break
		}
	}
	if v == 0 {
		return nil, errors.New("too long for a QR code")
	}
	codewords := qrInterleave(qrM[v], qrBits(v, data))
	q := newQRMatrix(v)
	q.drawFunctions()
	q.drawCodewords(codewords)
	best, bestPenalty := -1, 0
	for mask := range 8 {
		q.applyMask(mask)
		q.drawFormat(mask)
		if p := q.penalty(); best < 0 || p < bestPenalty {
			best, bestPenalty = mask, p
		}
		q.applyMask(mask) // undoes it
	}
	q.applyMask(best)
	q.drawFormat(best)
	rows := make([]string, q.size)
	for y := range q.size {
		var sb strings.Builder
		for x := range q.size {
			if q.dark[y][x] {
				sb.WriteByte('1')
			} else {
				sb.WriteByte('0')
			}
		}
		rows[y] = sb.String()
	}
	return rows, nil
}

// qrLevel is a version's blocks at level M: blocks1 of data1 codewords,
// then blocks2 of data1+1, each followed by ec error-correction codewords.
type qrLevel struct{ ec, blocks1, data1, blocks2 int }

func (l qrLevel) data() int { return l.blocks1*l.data1 + l.blocks2*(l.data1+1) }

var qrM = [11]qrLevel{
	{},
	{10, 1, 16, 0}, {16, 1, 28, 0}, {26, 1, 44, 0}, {18, 2, 32, 0}, {24, 2, 43, 0},
	{16, 4, 27, 0}, {18, 4, 31, 0}, {22, 2, 38, 2}, {22, 3, 36, 2}, {26, 4, 43, 1},
}

// qrAlign are the centers of a version's alignment patterns.
var qrAlign = [11][]int{
	{}, {}, {6, 18}, {6, 22}, {6, 26}, {6, 30}, {6, 34},
	{6, 22, 38}, {6, 24, 42}, {6, 26, 46}, {6, 28, 50},
}

func countBits(v int) int {
	if v < 10 {
		return 8
	}
	return 16
}

// qrBits is the data codewords: mode, count, bytes, terminator, padding.
func qrBits(v int, data []byte) []byte {
	var bits []bool
	put := func(val, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, val>>i&1 == 1)
		}
	}
	put(0b0100, 4)
	put(len(data), countBits(v))
	for _, b := range data {
		put(int(b), 8)
	}
	capacity := qrM[v].data() * 8
	put(0, min(4, capacity-len(bits)))
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	out := make([]byte, 0, qrM[v].data())
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for j := range 8 {
			if bits[i+j] {
				b |= 1 << (7 - j)
			}
		}
		out = append(out, b)
	}
	for pad := 0; len(out) < qrM[v].data(); pad++ {
		out = append(out, [2]byte{0xEC, 0x11}[pad%2])
	}
	return out
}

// qrInterleave splits the data into blocks, adds each one's error
// correction, and interleaves them as the symbol reads them.
func qrInterleave(l qrLevel, data []byte) []byte {
	var blocks, ecs [][]byte
	gen := rsDivisor(l.ec)
	for i := range l.blocks1 + l.blocks2 {
		n := l.data1
		if i >= l.blocks1 {
			n++
		}
		blocks = append(blocks, data[:n])
		ecs = append(ecs, rsRemainder(data[:n], gen))
		data = data[n:]
	}
	var out []byte
	for i := range l.data1 + 1 {
		for _, b := range blocks {
			if i < len(b) {
				out = append(out, b[i])
			}
		}
	}
	for i := range l.ec {
		for _, e := range ecs {
			out = append(out, e[i])
		}
	}
	return out
}

// gfMul multiplies in GF(256) modulo x^8+x^4+x^3+x^2+1.
func gfMul(x, y byte) byte {
	var z int
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ (z>>7)*0x11D
		z ^= int(y>>i&1) * int(x)
	}
	return byte(z)
}

// rsDivisor is the Reed-Solomon generator of a degree, without its leading
// 1.
func rsDivisor(degree int) []byte {
	d := make([]byte, degree)
	d[degree-1] = 1
	root := byte(1)
	for range degree {
		for j := range d {
			d[j] = gfMul(d[j], root)
			if j+1 < len(d) {
				d[j] ^= d[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return d
}

// rsRemainder is the error correction of data.
func rsRemainder(data, divisor []byte) []byte {
	r := make([]byte, len(divisor))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i, c := range divisor {
			r[i] ^= gfMul(c, f)
		}
	}
	return r
}

type qrMatrix struct {
	version, size int
	dark, fixed   [][]bool
}

func newQRMatrix(v int) *qrMatrix {
	q := &qrMatrix{version: v, size: 17 + 4*v}
	for range q.size {
		q.dark = append(q.dark, make([]bool, q.size))
		q.fixed = append(q.fixed, make([]bool, q.size))
	}
	return q
}

func (q *qrMatrix) set(x, y int, dark bool) { q.dark[y][x], q.fixed[y][x] = dark, true }

// drawFunctions draws what is not data: finders and their separators,
// timing, alignment, the version, and room for the format.
func (q *qrMatrix) drawFunctions() {
	for i := range q.size {
		q.set(6, i, i%2 == 0)
		q.set(i, 6, i%2 == 0)
	}
	for _, c := range [][2]int{{3, 3}, {q.size - 4, 3}, {3, q.size - 4}} {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := c[0]+dx, c[1]+dy
				if x >= 0 && x < q.size && y >= 0 && y < q.size {
					d := max(abs(dx), abs(dy))
					q.set(x, y, d != 2 && d != 4)
				}
			}
		}
	}
	pos := qrAlign[q.version]
	n := len(pos)
	for i := range n {
		for j := range n {
			if i == 0 && j == 0 || i == 0 && j == n-1 || i == n-1 && j == 0 {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					q.set(pos[i]+dx, pos[j]+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	q.drawFormat(0)
	if q.version >= 7 {
		bits := qrVersionBits(q.version)
		for i := range 18 {
			dark := bits>>i&1 == 1
			a, b := q.size-11+i%3, i/3
			q.set(a, b, dark)
			q.set(b, a, dark)
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// qrFormatBits are the 15 format bits of level M and a mask.
func qrFormatBits(mask int) int {
	data := 0b00<<3 | mask // M is 00
	rem := data
	for range 10 {
		rem = rem<<1 ^ (rem>>9)*0x537
	}
	return (data<<10 | rem) ^ 0x5412
}

// qrVersionBits are the 18 version bits (versions 7 and up).
func qrVersionBits(v int) int {
	rem := v
	for range 12 {
		rem = rem<<1 ^ (rem>>11)*0x1F25
	}
	return v<<12 | rem
}

func (q *qrMatrix) drawFormat(mask int) {
	bits := qrFormatBits(mask)
	bit := func(i int) bool { return bits>>i&1 == 1 }
	for i := range 6 {
		q.set(8, i, bit(i))
	}
	q.set(8, 7, bit(6))
	q.set(8, 8, bit(7))
	q.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		q.set(14-i, 8, bit(i))
	}
	for i := range 8 {
		q.set(q.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		q.set(8, q.size-15+i, bit(i))
	}
	q.set(8, q.size-8, true) // the dark module
}

// drawCodewords places the bits in the zigzag from the bottom right, two
// columns at a time, skipping the vertical timing column.
func (q *qrMatrix) drawCodewords(data []byte) {
	i := 0
	for right := q.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := range q.size {
			for j := range 2 {
				x := right - j
				y := vert
				if (right+1)&2 == 0 {
					y = q.size - 1 - vert
				}
				if !q.fixed[y][x] && i < len(data)*8 {
					q.dark[y][x] = data[i>>3]>>(7-i&7)&1 == 1
					i++
				}
			}
		}
	}
}

func qrMask(mask, x, y int) bool {
	switch mask {
	case 0:
		return (x+y)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (x+y)%3 == 0
	case 4:
		return (x/3+y/2)%2 == 0
	case 5:
		return x*y%2+x*y%3 == 0
	case 6:
		return (x*y%2+x*y%3)%2 == 0
	default:
		return ((x+y)%2+x*y%3)%2 == 0
	}
}

func (q *qrMatrix) applyMask(mask int) {
	for y := range q.size {
		for x := range q.size {
			if !q.fixed[y][x] && qrMask(mask, x, y) {
				q.dark[y][x] = !q.dark[y][x]
			}
		}
	}
}

// penalty scores how hard the symbol is to read (the standard's four
// rules); the mask with the lowest is used.
func (q *qrMatrix) penalty() int {
	p, darkCount := 0, 0
	at := func(x, y int, row bool) bool {
		if row {
			return q.dark[y][x]
		}
		return q.dark[x][y]
	}
	finder := []bool{true, false, true, true, true, false, true}
	for _, row := range []bool{true, false} {
		for a := range q.size {
			run := 0
			for b := range q.size {
				if b > 0 && at(b, a, row) == at(b-1, a, row) {
					run++
				} else {
					run = 1
				}
				if run == 5 {
					p += 3
				} else if run > 5 {
					p++
				}
			}
			for b := 0; b+7 <= q.size; b++ {
				match := true
				for k, d := range finder {
					if at(b+k, a, row) != d {
						match = false
						break
					}
				}
				if !match {
					continue
				}
				light := func(from, to int) bool {
					for k := from; k < to; k++ {
						if k >= 0 && k < q.size && at(k, a, row) {
							return false
						}
					}
					return true
				}
				if light(b-4, b) || light(b+7, b+11) {
					p += 40
				}
			}
		}
	}
	for y := range q.size {
		for x := range q.size {
			if q.dark[y][x] {
				darkCount++
			}
			if x+1 < q.size && y+1 < q.size {
				c := q.dark[y][x]
				if q.dark[y][x+1] == c && q.dark[y+1][x] == c && q.dark[y+1][x+1] == c {
					p += 3
				}
			}
		}
	}
	total := q.size * q.size
	p += abs(darkCount*100/total-50) / 5 * 10
	return p
}
