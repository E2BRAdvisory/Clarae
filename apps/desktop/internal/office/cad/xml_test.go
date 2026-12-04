package cad

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

func xmlDecoder(s string) func() error {
	return func() error {
		dec := xml.NewDecoder(strings.NewReader(s))
		for {
			_, err := dec.Token()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
		}
	}
}
