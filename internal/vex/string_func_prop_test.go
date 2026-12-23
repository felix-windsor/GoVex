package vex

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestStringFuncPropForwardsInputValue(t *testing.T) {
	opts := DefaultOptions()
	opts.SourceFile = "Input.gox"

	src := `mod app

export component Input(onInput func(string) = nil, onChange func(string) = nil) {
	return <input type="text" aria-label="Text" onInput={onInput} onChange={onChange} />
}
`
	outBytes, err := CompileSource(src, opts)
	if err != nil {
		t.Fatalf("CompileSource failed: %v", err)
	}
	code := string(outBytes)

	if _, parseErr := parser.ParseFile(token.NewFileSet(), "", code, 0); parseErr != nil {
		t.Fatalf("compiled Go output failed go/parser.ParseFile: %v\n%s", parseErr, code)
	}

	for _, name := range []string{"onInput", "onChange"} {
		if strings.Contains(code, name+"()") {
			t.Fatalf("func(string) prop %s emitted a zero-argument call %q; want the input value forwarded:\n%s", name, name+"()", code)
		}
		for _, want := range []string{"if " + name + " != nil {", name + "(__v)"} {
			if !strings.Contains(code, want) {
				t.Fatalf("func(string) prop %s: want %q forwarding the input value, in compiled code:\n%s", name, want, code)
			}
		}
	}
}

func TestLocalStringHandlerForwardsInputValue(t *testing.T) {
	src := `mod app

export component Search() {
	state query = ""
	handleInput := func(v string) { query = v }
	var choose func(string) = func(value string) { query = value }
	clear := func() {
		nested := func() {
			clear := func(s string) {}
			clear("")
		}
		nested()
	}
	return (
		<div>
			<input type="text" aria-label="Search" onInput={handleInput} onChange={choose} />
			<button type="button" onClick={clear}>Clear</button>
		</div>
	)
}
`
	opts := DefaultOptions()
	opts.SourceFile = "Search.gox"
	out, err := CompileSource(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	code := string(out)
	for _, call := range []string{"handleInput(__v)", "choose(__v)", "clear()"} {
		if !strings.Contains(code, call) {
			t.Fatalf("missing call %s in generated Go:\n%s", call, code)
		}
	}
}
