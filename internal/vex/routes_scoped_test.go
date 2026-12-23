package vex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/govex-go/govex/internal/modfile"
)

func TestScopedLayoutAndGuardBlocks(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"core/layouts", "core/pages"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "core/layouts/Layouts.gox"), []byte(`mod layouts
import "govex/router"
export component Main() { return <div><router.Outlet /></div> }
export component DocsShell() { return <section><router.Outlet /></section> }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "core/pages/Pages.gox"), []byte(`mod pages
export component Home() { return <h1>Home</h1> }
export component Docs() { return <h1>Docs</h1> }
export component ButtonDoc() { return <h1>Button</h1> }
export component NotFound() { return <h1>404</h1> }
`), 0o644); err != nil {
		t.Fatal(err)
	}

	mf, err := modfile.Parse(`map {
    layouts -> "./core/layouts/"
    pages   -> "./core/pages/"
}`)
	if err != nil {
		t.Fatal(err)
	}
	mf.RootDir = dir

	opts := DefaultOptions()
	opts.ModFile = mf
	opts.GenModule = "__gox_internal__"

	appSrc := `mod __app__

from "layouts" use { Main, DocsShell }
from "pages"   use { Home, Docs, ButtonDoc, NotFound }

routes {
    "/" -> Home

    layout Main {
        "/docs" -> Docs
        layout DocsShell {
            "/components/button" -> ButtonDoc
        }
        _ -> NotFound
    }
}
`
	out, err := CompileSource(appSrc, opts)
	if err != nil {
		t.Fatalf("CompileSource failed: %v", err)
	}
	got := string(out)

	if !strings.Contains(got, `tree.Add("/", func(ctx *goxrt.Context`) || strings.Contains(got, "NewHome(ctx), true\n\t}, goxrouter.WithLayouts") {
		t.Fatalf("expected Home route without layouts, got:\n%s", got)
	}
	if !strings.Contains(got, `tree.Add("/docs",`) || !strings.Contains(got, `goxrouter.WithLayouts(goxrouter.LayoutEntry{Key: "Main", Factory: func(ctx *goxrt.Context) goxrt.Component { return layouts.NewMain(ctx) }})`) {
		t.Fatalf("expected /docs route with Main layout, got:\n%s", got)
	}
	if !strings.Contains(got, `tree.Add("/components/button",`) || !strings.Contains(got, `goxrouter.WithLayouts(goxrouter.LayoutEntry{Key: "Main", Factory: func(ctx *goxrt.Context) goxrt.Component { return layouts.NewMain(ctx) }}, goxrouter.LayoutEntry{Key: "DocsShell", Factory: func(ctx *goxrt.Context) goxrt.Component { return layouts.NewDocsShell(ctx) }})`) {
		t.Fatalf("expected /components/button route with nested Main + DocsShell layouts, got:\n%s", got)
	}
	if !strings.Contains(got, `tree.NotFound(func(ctx *goxrt.Context`) || !strings.Contains(got, `return pages.NewNotFound(ctx), true`) {
		t.Fatalf("expected NotFound fallback with Main layout, got:\n%s", got)
	}
}
