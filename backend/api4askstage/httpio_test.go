package api4askstage

import (
	"reflect"
	"testing"
)

func TestOneObjectAcceptsScalarArrays(t *testing.T) {
	type body struct {
		Labels []string `json:"labels"`
	}
	if err := oneObject([]byte(`{"labels":["first","second"]}`), fieldNames(reflect.TypeFor[body]())); err != nil {
		t.Fatal(err)
	}
}
