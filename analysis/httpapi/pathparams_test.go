package httpapi

import (
	"reflect"
	"testing"
)

func TestExtractPathParams(t *testing.T) {
	params := extractPathParams("/users/:id/:id/orders/:order_id")
	var names []string
	for _, p := range params {
		names = append(names, p.Name)
		if p.Type == nil {
			t.Fatalf("path parameter %q has no resolved type", p.Name)
		}
	}
	if want := []string{"id", "order_id"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("got path params %v, want %v", names, want)
	}
}

func TestExpandPathParams(t *testing.T) {
	got := ExpandPathParams("/users/:id/:id/orders/:order_id", func(name string) string {
		return "<" + name + ">"
	})
	want := "/users/<id>/<id>/orders/<order_id>"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	if got := ExpandPathParams("/ping", func(string) string { return "!" }); got != "/ping" {
		t.Fatalf("unexpected expansion of URL without params: %q", got)
	}
}
