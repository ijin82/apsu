package jniunicode

import "unicode/utf16"

// Units converts a Go UTF-8 string into UTF-16 code units suitable for JNI's
// NewString, preserving supplementary characters and embedded NULs.
func Units(value string) []uint16 {
	return utf16.Encode([]rune(value))
}
