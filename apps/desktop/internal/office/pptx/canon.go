package pptx

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// canonJSON is the JSON of v with nulls, empty arrays and empty objects removed and the keys
// sorted, so that a model that went through a frontend (which turns nil slices into [] and back)
// compares equal to the one that left Go.
func canonJSON(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var x any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&x); err != nil {
		return raw
	}
	x, _ = prune(x)
	out, _ := json.Marshal(x)
	return out
}

func prune(x any) (any, bool) {
	switch t := x.(type) {
	case nil:
		return nil, false
	case []any:
		out := t[:0:0]
		for _, e := range t {
			if p, keep := prune(e); keep {
				out = append(out, p)
			} else {
				out = append(out, nil) // a null inside an array keeps its slot
			}
		}
		if len(out) == 0 {
			return nil, false
		}
		return out, true
	case map[string]any:
		for k, e := range t {
			if p, keep := prune(e); keep {
				t[k] = p
			} else {
				delete(t, k)
			}
		}
		if len(t) == 0 {
			return nil, false
		}
		return t, true
	}
	return x, true
}

// same tells whether two model values are the same document.
func same(a, b any) bool { return bytes.Equal(canonJSON(a), canonJSON(b)) }

func digest(v any) string {
	sum := sha256.Sum256(canonJSON(v))
	return hex.EncodeToString(sum[:])
}
