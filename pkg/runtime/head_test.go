package runtime

import "testing"

func TestParseHeadTagsKeepsUnicodeTextAndClosingTags(t *testing.T) {
	for _, first := range []string{
		"<title>İstanbul</TITLE>",
		"<script>const unit = 'K';</script>",
		"<style>/* Ⱥ */</STYLE>",
	} {
		const next = `<meta name="description" content="next">`
		got := ParseHeadTags(first + next)
		if len(got) != 2 || got[0].HTML != first || got[1].HTML != next || got[1].Key != "meta:name:description" {
			t.Errorf("ParseHeadTags(%q) = %#v", first+next, got)
		}
	}
}
