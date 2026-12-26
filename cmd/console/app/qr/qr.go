// Package qr encodes a link as a QR code (ISO/IEC 18004), for a phone's camera
// to read off the screen. It does only what that takes: bytes, up to version
// 10, whose codes have 57 modules a side, at level M, which can be read with
// 15% of it hidden.
package qr

import "errors"

// A Code is a QR code's modules, by row; true is dark. What draws it is to
// leave a margin of 4 modules, all light.
type Code [][]bool

// ErrTooLong is for text that takes more than version 10.
var ErrTooLong = errors.New("too long for a QR code")

// versions are what each version, from 1, holds at level M: its codewords, how
// many blocks they're in, and how many of each block's are for error
// correction.
var versions = []struct{ codewords, blocks, correction int }{
	{26, 1, 10}, {44, 1, 16}, {70, 1, 26}, {100, 2, 18}, {134, 2, 24},
	{172, 4, 16}, {196, 4, 18}, {242, 4, 22}, {292, 5, 22}, {346, 5, 26},
}

// aligned are where the centers of a version's alignment patterns are, across
// and down.
var aligned = [][]int{
	{}, {6, 18}, {6, 22}, {6, 26}, {6, 30},
	{6, 34}, {6, 22, 38}, {6, 24, 42}, {6, 26, 46}, {6, 28, 50},
}

// Encode is text as the smallest code that holds it.
func Encode(text string) (Code, error) {
	for i, v := range versions {
		length := 8 // bits that say how long the text is
		if i+1 >= 10 {
			length = 16
		}
		room := v.codewords - v.blocks*v.correction
		if 4+length+8*len(text) > 8*room {
			continue
		}
		var b bits
		b.add(0b0100, 4) // bytes
		b.add(len(text), length)
		for _, c := range []byte(text) {
			b.add(int(c), 8)
		}
		b.add(0, min(4, 8*room-len(b))) // the end
		b.add(0, (8-len(b)%8)%8)
		for pad := 0xec; len(b) < 8*room; pad ^= 0xec ^ 0x11 {
			b.add(pad, 8)
		}
		return draw(i+1, interleave(b.bytes(), v.codewords, v.blocks, v.correction)), nil
	}
	return nil, ErrTooLong
}

type bits []bool

// add adds a number's last n bits.
func (b *bits) add(number, n int) {
	for i := n - 1; i >= 0; i-- {
		*b = append(*b, number>>i&1 == 1)
	}
}

func (b bits) bytes() []byte {
	out := make([]byte, len(b)/8)
	for i, bit := range b {
		if bit {
			out[i/8] |= 0x80 >> (i % 8)
		}
	}
	return out
}

// interleave splits data into blocks, the last of which may be longer by one,
// and takes a codeword of each in turn; then the same of their error
// correction.
func interleave(data []byte, codewords, blocks, correction int) []byte {
	short := len(data) / blocks
	longer := len(data) % blocks
	var datas, corrections [][]byte
	for i := range blocks {
		n := short
		if i >= blocks-longer {
			n++
		}
		datas = append(datas, data[:n])
		corrections = append(corrections, correct(data[:n], correction))
		data = data[n:]
	}
	out := make([]byte, 0, codewords)
	for _, all := range [][][]byte{datas, corrections} {
		for k := range all[blocks-1] {
			for _, block := range all {
				if k < len(block) {
					out = append(out, block[k])
				}
			}
		}
	}
	return out
}

// correct is the Reed-Solomon error correction of a block, n codewords: what's
// left of it, as a polynomial, divided by the product of (x - 2^i), for i < n.
func correct(data []byte, n int) []byte {
	divisor := make([]byte, n) // without its first coefficient, 1
	divisor[n-1] = 1
	root := byte(1)
	for range n {
		for j := range divisor {
			divisor[j] = times(divisor[j], root)
			if j+1 < n {
				divisor[j] ^= divisor[j+1]
			}
		}
		root = times(root, 2)
	}
	rest := make([]byte, n)
	for _, d := range data {
		factor := d ^ rest[0]
		copy(rest, rest[1:])
		rest[n-1] = 0
		for j := range rest {
			rest[j] ^= times(divisor[j], factor)
		}
	}
	return rest
}

// times multiplies in the field of 256 elements that QR codes use.
func times(a, b byte) byte {
	product := 0
	for i := 7; i >= 0; i-- {
		product = product<<1 ^ product>>7*0x11d
		product ^= int(b>>i&1) * int(a)
	}
	return byte(product)
}

// draw lays out a version's codewords, with the mask that has the fewest
// patterns that are hard to read.
func draw(version int, codewords []byte) Code {
	var best Code
	for mask := range masks {
		c := drawMasked(version, codewords, mask)
		if best == nil || c.penalty() < best.penalty() {
			best = c
		}
	}
	return best
}

var masks = []func(x, y int) bool{
	func(x, y int) bool { return (x+y)%2 == 0 },
	func(x, y int) bool { return y%2 == 0 },
	func(x, y int) bool { return x%3 == 0 },
	func(x, y int) bool { return (x+y)%3 == 0 },
	func(x, y int) bool { return (x/3+y/2)%2 == 0 },
	func(x, y int) bool { return x*y%2+x*y%3 == 0 },
	func(x, y int) bool { return (x*y%2+x*y%3)%2 == 0 },
	func(x, y int) bool { return ((x+y)%2+x*y%3)%2 == 0 },
}

func drawMasked(version int, codewords []byte, mask int) Code {
	size := 17 + 4*version
	c, fixed := make(Code, size), make(Code, size) // the modules that hold no codewords
	for y := range c {
		c[y], fixed[y] = make([]bool, size), make([]bool, size)
	}
	set := func(x, y int, dark bool) {
		if x >= 0 && y >= 0 && x < size && y < size {
			c[y][x], fixed[y][x] = dark, true
		}
	}
	// square is a pattern of rings, dark but for the one at distance light,
	// and any past dark.
	square := func(x, y, radius, light, dark int) {
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				d := max(dx, -dx, dy, -dy)
				set(x+dx, y+dy, d != light && d <= dark)
			}
		}
	}

	// Timing: a line that alternates, between the corners.
	for i := range size {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}
	// The three corners to find it by, each with a light edge.
	square(3, 3, 4, 2, 3)
	square(size-4, 3, 4, 2, 3)
	square(3, size-4, 4, 2, 3)
	centers := aligned[version-1]
	for i, x := range centers {
		for j, y := range centers {
			last := len(centers) - 1
			if i == 0 && j == 0 || i == 0 && j == last || i == last && j == 0 {
				continue // a corner's there
			}
			square(x, y, 2, 1, 2)
		}
	}
	// The level (M is 0) and the mask, twice.
	format := withCheck(mask, 10, 0x537) ^ 0x5412
	for i := range 15 {
		dark := format>>i&1 == 1
		// Around the first corner, but for the timing.
		switch {
		case i < 6:
			set(8, i, dark)
		case i < 8:
			set(8, i+1, dark)
		case i == 8:
			set(7, 8, dark)
		default:
			set(14-i, 8, dark)
		}
		// And by the other two.
		if i < 8 {
			set(size-1-i, 8, dark)
		} else {
			set(8, size-15+i, dark)
		}
	}
	set(8, size-8, true)
	// The version, twice, from 7 on.
	if version >= 7 {
		number := withCheck(version, 12, 0x1f25)
		for i := range 18 {
			dark := number>>i&1 == 1
			set(size-11+i%3, i/3, dark)
			set(i/3, size-11+i%3, dark)
		}
	}

	// The codewords, in columns of two from the right, up and then down.
	n := 0
	for right := size - 1; right > 0; right -= 2 {
		if right == 6 {
			right-- // past the timing
		}
		for i := range size {
			y := i
			if (right+1)&2 == 0 {
				y = size - 1 - i
			}
			for _, x := range []int{right, right - 1} {
				if fixed[y][x] {
					continue
				}
				dark := n < 8*len(codewords) && codewords[n/8]>>(7-n%8)&1 == 1
				c[y][x] = dark != masks[mask](x, y)
				n++
			}
		}
	}
	return c
}

// withCheck is a number followed by n bits to check it by: what's left as it's
// divided by a polynomial of that degree.
func withCheck(number, n, divisor int) int {
	rest := number
	for range n {
		rest = rest<<1 ^ rest>>(n-1)*divisor
	}
	return number<<n | rest
}

// penalty is how hard it is to read: for modules of one color in a row, 5 or
// more, and in squares of 4. (The standard has two more rules, which are to
// choose the mask by, and change little.)
func (c Code) penalty() int {
	total := 0
	run := func(at func(i int) bool) {
		n := 0
		for i := range c {
			if i > 0 && at(i) == at(i-1) {
				n++
			} else {
				n = 1
			}
			if n == 5 {
				total += 3
			} else if n > 5 {
				total++
			}
		}
	}
	for k := range c {
		run(func(i int) bool { return c[k][i] })
		run(func(i int) bool { return c[i][k] })
	}
	for y := range len(c) - 1 {
		for x := range len(c) - 1 {
			if d := c[y][x]; d == c[y][x+1] && d == c[y+1][x] && d == c[y+1][x+1] {
				total += 3
			}
		}
	}
	return total
}
