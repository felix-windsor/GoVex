package vex

import "testing"

func TestTranslateEventHandler(t *testing.T) {
	for _, tc := range []struct{ expr, param, body string }{
		{`log("a => b")`, "", `log("a => b")`},
		{`log("escaped \" => quote")`, "", `log("escaped \" => quote")`},
		{"log(`a => b`)", "", "log(`a => b`)"},
		{`log('\'', "=>")`, "", `log('\'', "=>")`},
		{`"a => b"`, "", `"a => b"`},
		{`wrap(() => save())`, "", `wrap(() => save())`},
		{`() => count++`, "", "count++"},
		{`(v) => log("=>", v)`, "v", `log("=>", v)`},
		{"save", "", "save()"},
	} {
		param, body := translateEventHandler(tc.expr)
		if param != tc.param || body != tc.body {
			t.Errorf("translateEventHandler(%q) = (%q, %q), want (%q, %q)", tc.expr, param, body, tc.param, tc.body)
		}
	}
}
