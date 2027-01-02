package conhost

import (
	"encoding/binary"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A codePage is how programs that don't use UTF-16 have text.
type codePage uint32

const utf8Page codePage = 65001

// decode makes UTF-8 of it.
func (p codePage) decode(text []byte) []byte {
	if p == utf8Page || len(text) == 0 {
		return text
	}
	wide := make([]uint16, len(text))
	n, err := windows.MultiByteToWideChar(uint32(p), 0, &text[0], int32(len(text)), &wide[0], int32(len(wide)))
	if err != nil {
		return text
	}
	return []byte(string(utf16.Decode(wide[:n])))
}

var wideCharToMultiByte = windows.NewLazySystemDLL("kernel32.dll").NewProc("WideCharToMultiByte")

func (p codePage) encode(text []uint16) []byte {
	if p != utf8Page && len(text) > 0 {
		out := make([]byte, 4*len(text))
		n, _, _ := wideCharToMultiByte.Call(uintptr(p), 0, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)), uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)), 0, 0)
		if n > 0 {
			return out[:n]
		}
	}
	return []byte(string(utf16.Decode(text)))
}

// wide is text's UTF-16, as bytes.
func wide(text []uint16) []byte {
	out := make([]byte, 0, 2*len(text))
	for _, c := range text {
		out = binary.LittleEndian.AppendUint16(out, c)
	}
	return out
}

// narrow makes UTF-8 of UTF-16. A character may begin in one text and end in the next:
// half is its first half.
func narrow(text []byte, half *rune) []byte {
	out := make([]byte, 0, len(text))
	for ; len(text) >= 2; text = text[2:] {
		c := rune(binary.LittleEndian.Uint16(text))
		if whole := utf16.DecodeRune(*half, c); whole != utf8.RuneError {
			out, *half = utf8.AppendRune(out, whole), 0
			continue
		}
		if *half != 0 {
			out, *half = utf8.AppendRune(out, utf8.RuneError), 0
		}
		if c >= 0xd800 && c < 0xdc00 {
			*half = c
			continue
		}
		out = utf8.AppendRune(out, c)
	}
	return out
}
