package fences_test

import (
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
)

func renderSpec(t *testing.T, spec string) string {
	t.Helper()
	out, err := ornadoc.RenderBody("```openapi\n" + spec + "\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOpenAPIDuplicateTag(t *testing.T) {
	out := renderSpec(t, `{"openapi":"3.0.0","tags":[{"name":"pets"},{"name":"pets"}],"paths":{"/pets":{"get":{"tags":["pets"],"summary":"List"}}}}`)
	if n := strings.Count(out, `>/pets</code>`); n != 1 {
		t.Errorf("the operation shows %d times, want once", n)
	}
}

// An operation's parameter replaces the path's one of the same name and place.
func TestOpenAPIParameterOverride(t *testing.T) {
	out := renderSpec(t, `{"openapi":"3.0.0","paths":{"/p":{"parameters":[{"name":"id","in":"query","description":"shared"},{"name":"id","in":"header","description":"other place"}],
"get":{"parameters":[{"name":"id","in":"query","description":"own"}]}}}}`)
	if strings.Contains(out, "shared") || !strings.Contains(out, "own") || !strings.Contains(out, "other place") {
		t.Errorf("want the operation's own parameter and the header one:\n%s", out)
	}
}
