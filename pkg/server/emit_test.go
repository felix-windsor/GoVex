package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	goxrt "github.com/govex-go/govex/pkg/runtime"
)

type emitTestComp struct {
	ctx *goxrt.Context
}

func (c *emitTestComp) Render(w io.Writer) error {
	_, err := io.WriteString(w, `<div>static</div>`)
	return err
}

func TestCtxEmitDeliveredOverWSAndClientJS(t *testing.T) {
	ctxCh := make(chan *goxrt.Context, 1)
	app := New("emit-test", func(ctx *goxrt.Context) goxrt.Component {
		select {
		case ctxCh <- ctx:
		default:
		}
		return &emitTestComp{ctx: ctx}
	})

	recJS := httptest.NewRecorder()
	app.ServeHTTP(recJS, httptest.NewRequest(http.MethodGet, "/_gox/client.js", nil))
	if !strings.Contains(recJS.Body.String(), `CustomEvent("gox:" + ev.name, { detail: ev.payload })`) {
		t.Fatalf("expected CustomEvent dispatch helper in /_gox/client.js")
	}

	srv := httptest.NewServer(app)
	defer srv.Close()

	conn, br := dialTestWS(t, srv.URL)
	defer conn.Close()

	mountedCtx := <-ctxCh
	// Drain initial mount/patch.
	_ = readTestWSMessage(t, br)

	// Emit a server-to-browser event without changing the rendered HTML.
	if !mountedCtx.Update(func() {
		mountedCtx.Emit("toast", map[string]any{"msg": "Saved!"})
	}) {
		t.Fatal("expected Update to succeed on live WS session")
	}

	msg := readTestWSMessage(t, br)
	if msg.Type != "patch" || len(msg.Events) != 1 || msg.Events[0].Name != "toast" {
		t.Fatalf("expected patch with toast event, got %+v", msg)
	}
	payload, ok := msg.Events[0].Payload.(map[string]any)
	if !ok || payload["msg"] != "Saved!" {
		t.Fatalf("unexpected event payload: %#v", msg.Events[0].Payload)
	}
}

type clientEffectTestComp struct {
	ctx    *goxrt.Context
	active bool
}

func (c *clientEffectTestComp) Render(w io.Writer) error {
	if c.active {
		c.ctx.ClientEffect(`return () => { window.__cleaned = true; };`)
		_, err := io.WriteString(w, `<div>active</div>`)
		return err
	}
	_, err := io.WriteString(w, `<div>idle</div>`)
	return err
}

func TestClientEffectMountAndUnmountOverWS(t *testing.T) {
	ctxCh := make(chan *goxrt.Context, 1)
	var comp *clientEffectTestComp
	app := New("effect-test", func(ctx *goxrt.Context) goxrt.Component {
		comp = &clientEffectTestComp{ctx: ctx, active: true}
		select {
		case ctxCh <- ctx:
		default:
		}
		return comp
	})

	recJS := httptest.NewRecorder()
	app.ServeHTTP(recJS, httptest.NewRequest(http.MethodGet, "/_gox/client.js", nil))
	if !strings.Contains(recJS.Body.String(), `syncClientEffects(msg.effects)`) {
		t.Fatalf("expected syncClientEffects in /_gox/client.js")
	}

	srv := httptest.NewServer(app)
	defer srv.Close()

	conn, br := dialTestWS(t, srv.URL)
	defer conn.Close()

	mountedCtx := <-ctxCh
	first := readTestWSMessage(t, br)
	if first.Effects == nil || len(*first.Effects) != 1 || (*first.Effects)[0].Key != "#fx:0" {
		t.Fatalf("expected 1 active effect on initial patch, got %+v", first.Effects)
	}

	// Unmount the effect-owning branch and verify an empty effects slice is sent to trigger cleanup.
	mountedCtx.Update(func() {
		comp.active = false
	})
	second := readTestWSMessage(t, br)
	if second.Effects == nil || len(*second.Effects) != 0 {
		t.Fatalf("expected empty non-nil effects slice on unmount to run cleanup, got %+v", second.Effects)
	}
}
