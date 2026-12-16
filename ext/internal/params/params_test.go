package params

import (
	"reflect"
	"testing"
)

type p struct {
	A string   `json:"a"`
	B *bool    `json:"b"`
	C []string `json:"c"`
	D int      `json:"d"`
}

func TestOver(t *testing.T) {
	c := []string{"x"}
	got := Over(p{A: "a", B: new(false), C: c}, p{A: "z", B: new(true), D: 3})
	if got.A != "a" || *got.B || !reflect.DeepEqual(got.C, []string{"x"}) || got.D != 3 {
		t.Errorf("%+v", got)
	}
	// A copy: its slices are not those of p.
	got.C[0] = "y"
	if c[0] != "x" {
		t.Errorf("shared: %v", c)
	}
}
