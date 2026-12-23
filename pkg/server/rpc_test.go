package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	goxrt "github.com/govex-go/govex/pkg/runtime"
)

func TestServerFuncRPCEndpoint(t *testing.T) {
	goxrt.RegisterServerFunc("test.Add", func(_ *goxrt.Context, rawArgs []json.RawMessage) (any, error) {
		if len(rawArgs) != 2 {
			return nil, goxrt.ErrInvalidRPCArg
		}
		a, err := goxrt.DecodeRPCArg[int](rawArgs[0])
		if err != nil {
			return nil, err
		}
		b, err := goxrt.DecodeRPCArg[int](rawArgs[1])
		if err != nil {
			return nil, err
		}
		return a + b, nil
	})

	app := New("RPCTest", func(ctx *goxrt.Context) goxrt.Component {
		return &rapidClickCounterComp{ctx: ctx}
	})

	// 1. GET is rejected with 405.
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/_gox/rpc", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /_gox/rpc status = %d, want 405", rec.Code)
	}

	// 2. Cross-origin POST is rejected with 403.
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "https://app.example.com/_gox/rpc", strings.NewReader(`{"name":"test.Add","args":[1,2]}`))
	req.Host = "app.example.com"
	req.Header.Set("Origin", "https://evil.example")
	app.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST /_gox/rpc status = %d, want 403", rec.Code)
	}

	// 3. Unknown server func returns 404.
	rec = httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/_gox/rpc", strings.NewReader(`{"name":"test.Missing","args":[]}`)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown RPC status = %d, want 404", rec.Code)
	}

	// 4. Untrusted invalid arg type returns 400.
	rec = httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/_gox/rpc", strings.NewReader(`{"name":"test.Add","args":["bad",2]}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid arg type status = %d, want 400", rec.Code)
	}

	// 5. Unknown JSON field in envelope returns 400.
	rec = httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/_gox/rpc", strings.NewReader(`{"name":"test.Add","args":[1,2],"extra":true}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, want 400", rec.Code)
	}

	// 6. Valid call returns 200 with result.
	rec = httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/_gox/rpc", bytes.NewBufferString(`{"name":"test.Add","args":[20,22]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("valid RPC status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var resp rpcResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error != "" || resp.Result != float64(42) {
		t.Fatalf("unexpected RPC response: %+v", resp)
	}
}

func TestServerFuncRPCHostileInputsAndGuards(t *testing.T) {
	goxrt.RegisterServerFunc("test.Panic", func(_ *goxrt.Context, _ []json.RawMessage) (any, error) {
		panic("secret internal db credentials")
	})
	goxrt.RegisterServerFunc("test.Typed", func(_ *goxrt.Context, rawArgs []json.RawMessage) (any, error) {
		if len(rawArgs) != 1 {
			return nil, goxrt.ErrInvalidRPCArg
		}
		return goxrt.DecodeRPCArg[int](rawArgs[0])
	})

	app := New("RPCSecurity", func(ctx *goxrt.Context) goxrt.Component {
		return &rapidClickCounterComp{ctx: ctx}
	})
	app.MaxEventRate = 2
	app.EventBurst = 2

	post := func(ip, origin, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "https://app.example.com/_gox/rpc", strings.NewReader(body))
		req.Host = "app.example.com"
		req.RemoteAddr = ip + ":12345"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		app.ServeHTTP(rec, req)
		return rec
	}

	// 1. Wrong arg type returns 400 with generic error (no Go type/json leak).
	rec := post("10.0.0.1", "https://app.example.com", `{"name":"test.Typed","args":["wrong"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong arg type status = %d, want 400", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "int") || strings.Contains(rec.Body.String(), "json:") {
		t.Fatalf("error leaked internal decode details: %s", rec.Body.String())
	}

	// 2. Oversized payload (> 1 MiB) / giant array returns 413.
	giant := `{"name":"test.Typed","args":[` + strings.Repeat("1,", 600000) + `1]}`
	rec = post("10.0.0.2", "https://app.example.com", giant)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized payload status = %d, want 413", rec.Code)
	}

	// 3. Deeply nested JSON (exceeds encoding/json maxNestingDepth) returns 400 cleanly.
	deep := `{"name":"test.Typed","args":[` + strings.Repeat("[", 11000) + `1` + strings.Repeat("]", 11000) + `]}`
	rec = post("10.0.0.3", "https://app.example.com", deep)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("deeply nested JSON status = %d, want 400", rec.Code)
	}

	// 4. Panic inside server func returns 500 with generic error (never leaks panic value).
	rec = post("10.0.0.4", "https://app.example.com", `{"name":"test.Panic","args":[]}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("panic response leaked internal value: %s", rec.Body.String())
	}

	// 5. Rate limiting blocks bursty callers with 429.
	if r1 := post("10.0.0.5", "https://app.example.com", `{"name":"test.Typed","args":[1]}`); r1.Code != http.StatusOK {
		t.Fatalf("1st RPC status = %d, want 200", r1.Code)
	}
	if r2 := post("10.0.0.5", "https://app.example.com", `{"name":"test.Typed","args":[2]}`); r2.Code != http.StatusOK {
		t.Fatalf("2nd RPC status = %d, want 200", r2.Code)
	}
	if r3 := post("10.0.0.5", "https://app.example.com", `{"name":"test.Typed","args":[3]}`); r3.Code != http.StatusTooManyRequests {
		t.Fatalf("3rd rapid RPC status = %d, want 429", r3.Code)
	}
}
