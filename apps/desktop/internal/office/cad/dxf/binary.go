package dxf

import (
	"encoding/binary"
	"encoding/hex"
	"math"
	"strconv"
	"strings"
)

// binKind is how a group code's value is stored in a binary DXF.
type binKind int

const (
	kString binKind = iota
	kInt16
	kInt32
	kInt64
	kFloat
	kBool
	kChunk
)

func kindOf(code int) binKind {
	switch {
	case code >= 0 && code <= 9, code >= 100 && code <= 102, code == 105:
		return kString
	case code >= 10 && code <= 59, code >= 110 && code <= 149, code >= 210 && code <= 239:
		return kFloat
	case code >= 60 && code <= 79, code >= 170 && code <= 179, code >= 270 && code <= 289:
		return kInt16
	case code >= 90 && code <= 99:
		return kInt32
	case code >= 160 && code <= 169:
		return kInt64
	case code >= 290 && code <= 299:
		return kBool
	case code >= 300 && code <= 309, code >= 320 && code <= 369:
		return kString
	case code >= 310 && code <= 319:
		return kChunk
	case code >= 370 && code <= 389, code >= 400 && code <= 409:
		return kInt16
	case code >= 390 && code <= 399, code >= 410 && code <= 419:
		return kString
	case code >= 420 && code <= 429, code >= 440 && code <= 459:
		return kInt32
	case code >= 430 && code <= 439, code >= 470 && code <= 481:
		return kString
	case code >= 460 && code <= 469:
		return kFloat
	case code >= 999 && code <= 1009:
		return kString
	case code >= 1010 && code <= 1059:
		return kFloat
	case code >= 1060 && code <= 1070:
		return kInt16
	case code == 1071:
		return kInt32
	}
	return kString
}

// parseBinary reads a binary DXF into the same structure as the text one. Strings are left as the
// bytes they are; the caller decodes them with the code page.
func parseBinary(data []byte, lim Limits) (*File, error) {
	pos := len(binarySignature)
	// R13+ writes every code on two bytes; R12 on one (255 introduces a two-byte code). The first
	// code is 0 ("SECTION"): 00 00 on two bytes, 00 'S' on one.
	wide := len(data) > pos+1 && data[pos] == 0 && data[pos+1] == 0
	var pairs []Pair
	bad := func(msg string) (*File, error) { return nil, &Error{Msg: "binary: " + msg} }
	for pos < len(data) {
		var code int
		if wide {
			if pos+2 > len(data) {
				return bad("truncated group code")
			}
			code = int(binary.LittleEndian.Uint16(data[pos:]))
			pos += 2
		} else {
			code = int(data[pos])
			pos++
			if code == 255 {
				if pos+2 > len(data) {
					return bad("truncated group code")
				}
				code = int(binary.LittleEndian.Uint16(data[pos:]))
				pos += 2
			}
		}
		var val string
		switch kindOf(code) {
		case kString:
			end := pos
			for end < len(data) && data[end] != 0 {
				end++
			}
			if end >= len(data) {
				return bad("unterminated string")
			}
			val = string(data[pos:end])
			pos = end + 1
		case kInt16:
			if pos+2 > len(data) {
				return bad("truncated value")
			}
			val = strconv.Itoa(int(int16(binary.LittleEndian.Uint16(data[pos:])))) //nolint:gosec // the file stores a signed two's complement value
			pos += 2
		case kInt32:
			if pos+4 > len(data) {
				return bad("truncated value")
			}
			val = strconv.Itoa(int(int32(binary.LittleEndian.Uint32(data[pos:])))) //nolint:gosec // the file stores a signed two's complement value
			pos += 4
		case kInt64:
			if pos+8 > len(data) {
				return bad("truncated value")
			}
			val = strconv.FormatInt(int64(binary.LittleEndian.Uint64(data[pos:])), 10) //nolint:gosec // the file stores a signed two's complement value
			pos += 8
		case kFloat:
			if pos+8 > len(data) {
				return bad("truncated value")
			}
			v := math.Float64frombits(binary.LittleEndian.Uint64(data[pos:]))
			val = FormatFloat(v)
			pos += 8
		case kBool:
			if pos+1 > len(data) {
				return bad("truncated value")
			}
			val = strconv.Itoa(int(data[pos]))
			pos++
		case kChunk:
			if pos+1 > len(data) {
				return bad("truncated value")
			}
			n := int(data[pos])
			pos++
			if pos+n > len(data) {
				return bad("truncated chunk")
			}
			val = strings.ToUpper(hex.EncodeToString(data[pos : pos+n]))
			pos += n
		}
		if len(pairs) >= lim.MaxPairs {
			return nil, tooLarge("more than %d pairs", lim.MaxPairs)
		}
		pairs = append(pairs, Pair{code, val})
	}
	f, err := structure(pairs)
	if err != nil {
		return nil, err
	}
	f.Binary = true
	f.EOL = "\n"
	return f, nil
}
