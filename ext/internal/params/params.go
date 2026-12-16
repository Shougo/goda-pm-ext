// Package params gives the params of an extension: those of its New over its
// defaults, copied before the params of the options go over them.
package params

import (
	"encoding/json"
	"reflect"
)

// Over gives a copy of p (its maps and slices are not shared) with its zero
// fields (nil for a pointer, a map, a slice or any) those of def.
func Over[T any](p, def T) T {
	v, d := reflect.ValueOf(&p).Elem(), reflect.ValueOf(def)
	for i := range v.NumField() {
		if f := v.Field(i); f.CanSet() && f.IsZero() {
			f.Set(d.Field(i))
		}
	}
	b, err := json.Marshal(p)
	if err != nil {
		return p
	}
	var out T
	if json.Unmarshal(b, &out) != nil {
		return p
	}
	return out
}
