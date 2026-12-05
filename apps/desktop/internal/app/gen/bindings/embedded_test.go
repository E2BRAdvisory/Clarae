//go:build !js

package main

import (
	"strings"
	"testing"

	"clarae/apps/desktop/internal/app/gen/bindings/fixture/other"
)

// embBase is embedded by embDTO; it reaches other.Tag only through a field.
type embBase struct {
	Label string          `json:"label"`
	Items []other.Tag     `json:"items"`
	Ptr   *[]other.Labels `json:"ptr,omitempty"`
}

// embDTO shadows the "items" field of its embedded struct, as sheet.SparklineGroup does.
type embDTO struct {
	embBase
	Items []embItem `json:"items"`
}

type embItem struct {
	N int `json:"n"`
}

type embService struct{}

func (*embService) Get() (embDTO, error) { return embDTO{}, nil }

// The structs reached through an embedded struct get their class, and a field the outer struct shadows is
// declared once (the outer one wins, like encoding/json).
func TestEmbeddedStructs(t *testing.T) {
	files, err := Generate([]any{&embService{}})
	if err != nil {
		t.Fatal(err)
	}
	models := string(files["go/models.ts"])
	for _, want := range []string{"export class Tag", "export class Labels", "export class embItem", "export class embDTO"} {
		if !strings.Contains(models, want) {
			t.Errorf("models.ts lacks %q:\n%s", want, models)
		}
	}
	_, class, _ := strings.Cut(models, "export class embDTO")
	class, _, _ = strings.Cut(class, "convertValues(a")
	if n := strings.Count(class, "    items: "); n != 1 {
		t.Errorf("items declared %d times, want 1:\n%s", n, class)
	}
	if !strings.Contains(class, "items: embItem[]") {
		t.Errorf("the outer items field does not win:\n%s", class)
	}
	if n := strings.Count(class, "this.items = "); n != 1 {
		t.Errorf("items initialised %d times, want 1:\n%s", n, class)
	}
}
