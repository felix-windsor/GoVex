package vex

import (
	"testing"

	"github.com/govex-go/govex/internal/parser"
)

func TestLintUnsupportedNativeEvents(t *testing.T) {
	src := `mod test

component Demo() {
	return (
		<div>
			<div
				onClick={func() {}}
				onPointerEnter={func() {}}
				onPointerLeave={func() {}}
				onMouseEnter={func() {}}
				onMouseLeave={func() {}}
			></div>
			<div onWheel={func() {}}></div>
			<button type="button" onDoubleClick={func() {}}>x</button>
			<img src="/a.png" alt="a" onDragStart={func() {}} />
			<CustomCard onWheel={func() {}} onMouseMove={func() {}} />
			<div once="true"></div>
		</div>
	)
}
`
	file, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	warnings := Lint(file, Options{SourceFile: "Demo.gox"})
	var w039 []string
	for _, w := range warnings {
		if w.Code == "W039" {
			w039 = append(w039, w.Message)
		}
	}
	if len(w039) != 3 {
		t.Fatalf("expected 3 W039 warnings (onWheel, onDoubleClick, onDragStart), got %d: %v", len(w039), w039)
	}
}
