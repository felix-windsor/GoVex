package runtime_test

import (
	"strings"
	"testing"

	"github.com/govex-go/govex/pkg/flow"
	rt "github.com/govex-go/govex/pkg/runtime"
)

func TestFlowBindingIdentity(t *testing.T) {
	type stock struct {
		Quantities map[string]int
		private    bool
	}
	ctx := rt.NewContext()
	f := flow.Define("stock", stock{})
	handle := f.Use(ctx)
	attr := func(h any, field string, key any, fn, kind string) string {
		t.Helper()
		var out strings.Builder
		if err := rt.WriteFlowBinding(&out, "data-binding", h, field, key, fn, kind); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	const key = "unpublished item key"
	first := attr(handle, "Quantities", key, "", "")
	if first == "" || strings.Contains(first, key) || first != attr(f.Use(ctx), "Quantities", key, "", "") {
		t.Fatalf("expected a stable opaque binding, got %q", first)
	}
	if first == attr(handle, "Quantities", "other", "", "") ||
		first == attr(flow.DefineShared("stock", stock{}).Use(ctx), "Quantities", key, "", "") {
		t.Fatal("different keys or flow definitions must have distinct bindings")
	}
	if attr(handle, "Quantities", key, "add", "int") == "" {
		t.Fatal("expected an int intent on a map entry")
	}
	for _, got := range []string{
		attr(handle, "Quantities", key, "set", "string"),
		attr(handle, "Quantities", 17, "", ""),
		attr(handle, "Quantities", nil, "", ""),
		attr(handle, "private", nil, "", ""),
		attr(struct{}{}, "", nil, "", ""),
	} {
		if got != "" {
			t.Errorf("unexpected binding %q", got)
		}
	}
}
