package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	goxrt "github.com/govex-go/govex/pkg/runtime"
)

func TestClientJSIncludesExitAnimations(t *testing.T) {
	app := New("test", func(ctx *goxrt.Context) goxrt.Component { return nil })
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/_gox/client.js", nil))
	body := rec.Body.String()
	for _, want := range []string{
		`removeChildWithExit`,
		`data-gox-leaving`,
		`gox-leaving-styles`,
		`__goxLeaving`,
		`prefers-reduced-motion: reduce`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in /_gox/client.js", want)
		}
	}
}
