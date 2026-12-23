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

type viewportTestComp struct {
	ctx *goxrt.Context
}

func (c *viewportTestComp) Render(w io.Writer) error {
	vp := c.ctx.Viewport()
	_, err := fmt.Fprintf(w, `<div data-bp="%s" data-size="%dx%d">hello</div>`, vp.Breakpoint(), vp.Width, vp.Height)
	return err
}

func TestSSRViewportAndWSUpdate(t *testing.T) {
	app := New("vp-test", func(ctx *goxrt.Context) goxrt.Component {
		return &viewportTestComp{ctx: ctx}
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)")
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)

	body := rec.Body.String()
	if !strings.Contains(body, `data-gox-viewport="1"`) {
		t.Fatalf("expected data-gox-viewport=\"1\" in SSR shell, got:\n%s", body)
	}
	if !strings.Contains(body, `data-bp="mobile"`) {
		t.Fatalf("expected SSR User-Agent mobile guess in body, got:\n%s", body)
	}

	srv := httptest.NewServer(app)
	defer srv.Close()

	conn, br := dialTestWS(t, srv.URL)
	defer conn.Close()

	// Drain initial patch/mount.
	_ = readTestWSMessage(t, br)

	// Send desktop viewport dimensions from the browser.
	sendTestWSMessage(t, conn, clientMessage{
		Type:     "viewport",
		Viewport: &viewportPayload{Width: 1280, Height: 720, Touch: false},
	})

	msg := readTestWSMessage(t, br)
	if msg.Type != "patch" || !msg.Viewport {
		t.Fatalf("expected viewport patch message, got %+v", msg)
	}
	if !strings.Contains(msg.HTML, `data-bp="desktop"`) || !strings.Contains(msg.HTML, `data-size="1280x720"`) {
		t.Fatalf("expected updated desktop viewport in patch HTML, got:\n%s", msg.HTML)
	}
}
