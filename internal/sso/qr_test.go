package sso

import (
	"bytes"
	"strings"
	"testing"
)

func TestReedSolomon(t *testing.T) {
	// The standard's worked example: HELLO WORLD at 1-M.
	data := []byte{32, 91, 11, 120, 209, 114, 220, 77, 67, 64, 236, 17, 236, 17, 236, 17}
	want := []byte{196, 35, 39, 119, 235, 215, 231, 226, 93, 23}
	if got := rsRemainder(data, rsDivisor(10)); !bytes.Equal(got, want) {
		t.Fatalf("error correction = %v, want %v", got, want)
	}
}

func TestQRFormatAndVersionBits(t *testing.T) {
	// Level M's eight format strings and version 7's, from the standard's tables.
	want := []int{0b101010000010010, 0b101000100100101, 0b101111001111100, 0b101101101001011,
		0b100010111111001, 0b100000011001110, 0b100111110010111, 0b100101010100000}
	for mask, w := range want {
		if got := qrFormatBits(mask); got != w {
			t.Errorf("mask %d: format %015b, want %015b", mask, got, w)
		}
	}
	if got := qrVersionBits(7); got != 0x07C94 {
		t.Errorf("version 7 bits = %#x", got)
	}
}

// readQR reads the data codewords back out of a symbol, as a scanner does:
// the format says the mask, the zigzag gives the codewords, the blocks are
// put back together and each one's error correction must check.
func readQR(t *testing.T, rows []string) []byte {
	t.Helper()
	size := len(rows)
	v := (size - 17) / 4
	ref := newQRMatrix(v)
	ref.drawFunctions()
	bit := func(x, y int) bool { return rows[y][x] == '1' }
	format := 0
	for i := range 6 {
		if bit(8, i) {
			format |= 1 << i
		}
	}
	for i, xy := range [][2]int{{8, 7}, {8, 8}, {7, 8}} {
		if bit(xy[0], xy[1]) {
			format |= 1 << (6 + i)
		}
	}
	for i := 9; i < 15; i++ {
		if bit(14-i, 8) {
			format |= 1 << i
		}
	}
	mask := -1
	for m := range 8 {
		if qrFormatBits(m) == format {
			mask = m
		}
	}
	if mask < 0 {
		t.Fatalf("format %015b is not level M", format)
	}
	var bits []bool
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := range size {
			for j := range 2 {
				x, y := right-j, vert
				if (right+1)&2 == 0 {
					y = size - 1 - vert
				}
				if !ref.fixed[y][x] {
					bits = append(bits, bit(x, y) != qrMask(mask, x, y))
				}
			}
		}
	}
	l := qrM[v]
	n := l.blocks1 + l.blocks2
	var cw []byte
	for i := 0; i+8 <= len(bits); i += 8 {
		var b byte
		for j := range 8 {
			if bits[i+j] {
				b |= 1 << (7 - j)
			}
		}
		cw = append(cw, b)
	}
	blocks := make([][]byte, n)
	k := 0
	for i := range l.data1 + 1 {
		for b := range n {
			if i < l.data1 || b >= l.blocks1 {
				blocks[b] = append(blocks[b], cw[k])
				k++
			}
		}
	}
	gen := rsDivisor(l.ec)
	var data []byte
	for b := range n {
		var got []byte
		for i := range l.ec {
			got = append(got, cw[k+i*n+b])
		}
		if want := rsRemainder(blocks[b], gen); !bytes.Equal(got, want) {
			t.Fatalf("block %d: error correction does not check", b)
		}
		data = append(data, blocks[b]...)
	}
	return data
}

func TestQRRoundTrip(t *testing.T) {
	for _, text := range []string{
		"HELLO WORLD",
		TOTPURI("rendimiento", "carla@ldap.example.lan", "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"),
		strings.Repeat("rendimiento ", 17),
	} {
		rows, err := QR(text)
		if err != nil {
			t.Fatal(err)
		}
		size := len(rows)
		for _, r := range rows {
			if len(r) != size {
				t.Fatalf("row of %d modules in a %d symbol", len(r), size)
			}
		}
		// The three finders' corners.
		if rows[0][:7] != "1111111" || rows[0][size-7:] != "1111111" || rows[size-1][:7] != "1111111" {
			t.Fatalf("finders missing:\n%s", strings.Join(rows, "\n"))
		}
		if rows[size-8][8] != '1' {
			t.Fatal("dark module missing")
		}
		data := readQR(t, rows)
		v := (size - 17) / 4
		if !bytes.Equal(data, qrBits(v, []byte(text))) {
			t.Fatalf("%q read back wrong", text)
		}
		cc := countBits(v)
		n := 0
		bitAt := func(i int) int { return int(data[i/8]>>(7-i%8)) & 1 }
		for i := 4; i < 4+cc; i++ {
			n = n<<1 | bitAt(i)
		}
		if data[0]>>4 != 0b0100 || n != len(text) {
			t.Fatalf("mode %04b count %d", data[0]>>4, n)
		}
	}
	if _, err := QR(strings.Repeat("x", 300)); err == nil {
		t.Fatal("300 bytes fit")
	}
}
