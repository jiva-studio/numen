package chunking

import "testing"

// A CJK paragraph carries no spaces, so it is one word from end to end. The
// sentence punctuation inside it is not OCR noise, and the defaults must not
// refuse it as such.
func TestACJKParagraphWithSentencePunctuationIsClean(t *testing.T) {
	paragraph := "这是一个测试。这是另一个句子，用于验证全角标点！这样的文本真的可以通过吗？「当然可以」『没问题』、很好〜"

	defaults := Legibility{}.resolve()
	if !isLegible(paragraph, defaults) {
		t.Errorf("%q failed by the thresholds", paragraph)
	}
}

// Mixed scripts with a high ratio of unrelated symbols are what the dirty
// threshold exists to catch, and a more permissive isAllowedInside must not
// admit such a token.
func TestMixedScriptNoiseStaysDirty(t *testing.T) {
	noisy := "wo¤rda wo§rdb wo¥rdc wo¦rdd wo¨rde wo¤rdf wo§rdg wo¥rdh"

	defaults := Legibility{}.resolve()
	if isLegible(noisy, defaults) {
		t.Errorf("%q passed the thresholds", noisy)
	}
}

func TestLegibilityResolvesToTheDefaultThresholds(t *testing.T) {
	got := (Legibility{}).resolve()
	if got.Alphabetic != DefaultAlphabetic || got.Dirty != DefaultDirty {
		t.Errorf("resolve() = %+v, want the defaults", got)
	}
}
