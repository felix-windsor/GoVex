package modfile

import (
	"os"
	"path/filepath"
	"testing"
)

func writeExtFixture(t *testing.T, root, modName, goModule string) string {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	modGox := "pkg {\n  name -> \"" + modName + "\"\n  entry -> \"./entry.gox\"\n}\n"
	if err := os.WriteFile(filepath.Join(root, "_mod.gox"), []byte(modGox), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "entry.gox"), []byte("mod "+modName+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	goMod := "module " + goModule + " // comment\n\ngo 1.24\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestResolveGoModuleAlias(t *testing.T) {
	base := t.TempDir()
	extDir := writeExtFixture(t, filepath.Join(base, "ext"), "vexui", "github.com/Nehonix-Team/VexUI")

	appDir := filepath.Join(base, "app")
	if err := os.MkdirAll(filepath.Join(appDir, "core", "ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	appMod := `map {
  vexui -> local "../ext/"
  ui    -> local "../ext/"
  comps -> "./core/ui/"
}
`
	if err := os.WriteFile(filepath.Join(appDir, "_mod.gox"), []byte(appMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mf, err := LoadWithOptions(appDir, LoadOptions{AllowLocalExt: true})
	if err != nil {
		t.Fatalf("LoadWithOptions app: %v", err)
	}

	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"vexui", "github.com/Nehonix-Team/VexUI", true},
		{"vexui/toast", "github.com/Nehonix-Team/VexUI/toast", true},
		{"ui/theme/forms", "github.com/Nehonix-Team/VexUI/theme/forms", true},
		{"comps", "comps", false},
		{"comps/button", "comps/button", false},
		{"vexui/", "vexui/", false},
		{"vexui/../secret", "vexui/../secret", false},
		{"vexui//toast", "vexui//toast", false},
		{"vexui/./toast", "vexui/./toast", false},
		{"fmt", "fmt", false},
	}
	for _, tc := range cases {
		got, ok := mf.ResolveGoModuleAlias(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ResolveGoModuleAlias(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	// Extension's own _mod.gox resolves its pkg.name too.
	extMF, err := LoadWithOptions(extDir, LoadOptions{AllowLocalExt: true})
	if err != nil {
		t.Fatalf("LoadWithOptions ext: %v", err)
	}
	if got, ok := extMF.ResolveGoModuleAlias("vexui/toast"); !ok || got != "github.com/Nehonix-Team/VexUI/toast" {
		t.Fatalf("ext self ResolveGoModuleAlias(vexui/toast) = (%q, %v)", got, ok)
	}
}

func TestReadGoModModulePathQuoted(t *testing.T) {
	p := filepath.Join(t.TempDir(), "go.mod")
	if err := os.WriteFile(p, []byte("module \"example.com/my ext\" // note\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readGoModModulePath(p); got != "example.com/my ext" {
		t.Fatalf("readGoModModulePath() = %q, want %q", got, "example.com/my ext")
	}
}
