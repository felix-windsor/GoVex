package styles

import (
	"strconv"
	"testing"
)

func TestMergeSelectorBatches(t *testing.T) {
	shared := &Style{Color: "blue", Hover: &Style{Color: "green"}, Extra: map[string]string{"x": "old"}}
	base := Style{Rules: map[string]*Style{"nil": nil, "left": shared, "both": shared}}
	override := Style{Rules: map[string]*Style{"right": shared, "both": {Order: "2"}, "left": nil}}
	for i := 0; i < 20; i++ {
		base.Rules[strconv.Itoa(i)] = shared
	}
	got := base.Merge(override).Rules
	if v, ok := got["nil"]; !ok || v != nil || len(got) != 24 {
		t.Fatalf("nil selector or key count changed: %d selectors", len(got))
	}
	if got["both"].Order != "2" || got["right"].Color != "blue" || got["left"].Color != "blue" {
		t.Fatal("overlapping or one-sided selectors lost a declaration")
	}
	for k, v := range got {
		if k == "nil" {
			continue
		}
		if v == nil || v.Color != "blue" || v.Hover.Color != "green" || v.Extra["x"] != "old" {
			t.Fatalf("selector %q missing or aliased with an earlier result", k)
		}
		v.Color, v.Hover.Color, v.Extra["x"] = k, k, k
	}
	if shared.Color != "blue" || shared.Hover.Color != "green" || shared.Extra["x"] != "old" {
		t.Fatal("editing the merged rules mutated the source")
	}
}

func TestMergeDoesNotShareEmptyNestedMaps(t *testing.T) {
	leaf := &Style{Extra: map[string]string{}, Rules: map[string]*Style{}}
	source := Style{Themes: map[string]*Style{"dark": leaf}}
	clone := source.Merge(Style{}).Themes["dark"]
	clone.Extra["padding"] = "1px"
	clone.Rules[" a"] = &Style{Color: "red"}
	if len(leaf.Extra) != 0 || len(leaf.Rules) != 0 {
		t.Fatal("empty maps were shared with the source")
	}
}
