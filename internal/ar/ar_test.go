package ar

import "testing"

func TestShapesBAB(t *testing.T) {
	// باب: initial, final, isolated when read right to left.
	got := Bidi("باب")
	want := string([]rune{0xFE8F, 0xFE8E, 0xFE91})
	if got != want {
		t.Fatalf("got %q (% x), want %q (% x)", got, []rune(got), want, []rune(want))
	}
}

func TestLamAlefLigature(t *testing.T) {
	got := Bidi("لا")
	if len([]rune(got)) != 1 || []rune(got)[0] != 0xFEFB {
		t.Fatalf("lam-alef ligature missing: % x", []rune(got))
	}
}

func TestNumbersStayLeftToRight(t *testing.T) {
	got := Bidi("سعر 500 جنيه")
	runes := []rune(got)
	s := string(runes)
	// the digits must not be reversed
	found := false
	for i := 0; i+2 < len(runes); i++ {
		if runes[i] == '5' && runes[i+1] == '0' && runes[i+2] == '0' {
			found = true
		}
	}
	if !found {
		t.Fatalf("digits got reversed: %q", s)
	}
}

func TestRightJoiningLetterDoesNotConnect(t *testing.T) {
	// دا: د is right-joining only, so ا must be isolated.
	got := []rune(Bidi("دا"))
	if got[0] != 0xFE8D { // alef isolated
		t.Fatalf("alef should be isolated, got % x", got)
	}
}

func TestBracketsMirrorInsideArabic(t *testing.T) {
	got := []rune(Bidi("دفعة (تجريبية)"))
	if len(got) == 0 {
		t.Fatal("empty")
	}
	// Visual order: the closing bracket sits at the left edge.
	if got[0] != ')' {
		t.Fatalf("leftmost rune = %q, want )", string(got[0]))
	}
	// د is right-joining only, so it keeps its isolated shape (U+FEA9).
	if got[len(got)-1] != 0xFEA9 {
		t.Fatalf("rightmost rune = % x, want the isolated dal", got[len(got)-1])
	}
}
