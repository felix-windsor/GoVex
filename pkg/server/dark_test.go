package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	goxrt "github.com/govex-go/govex/pkg/runtime"
)

func TestClientJSIncludesDarkModeSync(t *testing.T) {
	app := New("test", func(ctx *goxrt.Context) goxrt.Component { return nil })
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/_gox/client.js", nil))
	body := rec.Body.String()
	for _, want := range []string{`applyDark(msg.dark)`, `syncInitialDark(`, `hasSavedDark()`, `gox-dark`} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in /_gox/client.js", want)
		}
	}
}

func TestToggleDarkRespectsSyncedClientPreferenceWithoutRenderRead(t *testing.T) {
	ctx := goxrt.NewContext()
	// Simulate a component that only calls ctx.ToggleDark() on click without reading ctx.Dark() in render.
	if ctx.UsesDark() {
		t.Fatal("expected UsesDark() == false before Dark()/SetDark()")
	}
	if !ctx.SyncClientDark(true) {
		t.Fatal("expected SyncClientDark(true) to apply browser preference")
	}
	if got := ctx.ToggleDark(); got {
		t.Fatalf("expected ToggleDark() after SyncClientDark(true) to switch to false, got %v", got)
	}
	dark, set, persist := ctx.DarkState()
	if dark || !set || !persist {
		t.Fatalf("unexpected DarkState after toggle: dark=%v set=%v persist=%v", dark, set, persist)
	}
}

type darkToggleTestComp struct {
	ctx *goxrt.Context
}

func (c *darkToggleTestComp) Render(w io.Writer) error {
	label := "Dark"
	if c.ctx.Dark() {
		label = "Light"
	}
	c.ctx.RegisterHandler("toggle", func([]any) {
		c.ctx.ToggleDark(true)
	})
	_, err := fmt.Fprintf(w, `<button type="button" data-gox-on-click="toggle">%s</button>`, label)
	return err
}

func TestWSDarkMessageSyncsServerContext(t *testing.T) {
	app := New("dark-test", func(ctx *goxrt.Context) goxrt.Component {
		return &darkToggleTestComp{ctx: ctx}
	})

	srv := httptest.NewServer(app)
	defer srv.Close()

	conn, br := dialTestWS(t, srv.URL)
	defer conn.Close()

	initMsg := readTestWSMessage(t, br)
	if !strings.Contains(initMsg.HTML, ">Dark</button>") {
		t.Fatalf("expected initial Dark label, got: %+v", initMsg)
	}

	// Browser syncs persisted localStorage["gox-dark"] === "1".
	darkTrue := true
	sendTestWSMessage(t, conn, clientMessage{
		Type: "dark",
		Dark: &darkTrue,
	})

	synced := readTestWSMessage(t, br)
	if synced.Type != "patch" || !strings.Contains(synced.HTML, ">Light</button>") {
		t.Fatalf("expected patch updating label to Light after dark sync, got: %+v", synced)
	}

	// First click on ToggleDark(true) must flip true -> false immediately.
	sendTestWSMessage(t, conn, clientMessage{
		Type: "event",
		ID:   "toggle",
		Gen:  synced.Gen,
		Seq:  1,
	})

	toggled := readTestWSMessage(t, br)
	if toggled.Type != "patch" || !strings.Contains(toggled.HTML, ">Dark</button>") {
		t.Fatalf("expected first click to switch label back to Dark, got: %+v", toggled)
	}
	if toggled.Dark == nil || toggled.Dark.Enabled || !toggled.Dark.Persist {
		t.Fatalf("expected dark payload {enabled:false, persist:true}, got: %+v", toggled.Dark)
	}
}
