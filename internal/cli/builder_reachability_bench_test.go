package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/govex-go/govex/internal/modfile"
)

func BenchmarkNamedPackageReachability(b *testing.B) {
	dir := b.TempDir()
	dep := filepath.Join(dir, ".gox", "pkg", "widgets")
	leaves := filepath.Join(dep, "leaves")
	if err := os.MkdirAll(leaves, 0o755); err != nil {
		b.Fatal(err)
	}
	write := func(path, content string) {
		b.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	var names []string
	for i := 0; i < 32; i++ {
		name := fmt.Sprintf("Widget%d", i)
		names = append(names, name)
		write(filepath.Join(leaves, name+".gox"), fmt.Sprintf("mod leaves\n\nexport component %s() {\n    return <div>%s</div>\n}\n", name, strings.Repeat("<span>value</span>", 16)))
	}
	selected := strings.Join(names, ", ")
	app := filepath.Join(dir, "App.gox")
	write(app, "mod app\n\nfrom \"widgets\" use { "+selected+" }\n")
	write(filepath.Join(dir, "_mod.gox"), "map {\nwidgets -> \"./.gox/pkg/widgets/\"\n}\n")
	write(filepath.Join(dep, "_mod.gox"), "pkg {\nname -> \"widgets\"\nentry -> \"./index.gox\"\n}\nmap {\nleaves -> \"./leaves/\"\n}\n")
	write(filepath.Join(dep, "index.gox"), "mod widgets\n\nfrom \"leaves\" export { "+selected+" }\n")
	mf, err := modfile.Load(dir)
	if err != nil {
		b.Fatal(err)
	}
	appFiles := []string{app}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if n := len(collectReachableExternalFiles(appFiles, mf)); n != len(names)+1 {
			b.Fatalf("selected %d external files; want %d", n, len(names)+1)
		}
	}
}
