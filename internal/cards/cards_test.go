package cards

import (
	"strings"
	"testing"
)

func TestGenerateCode(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 5000; i++ {
		c, err := GenerateCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(c) != CodeLength {
			t.Fatalf("bad length %d", len(c))
		}
		for _, r := range c {
			if !strings.ContainsRune(CodeAlphabet, r) {
				t.Fatalf("code %q has disallowed rune %q", c, r)
			}
		}
		seen[c] = true
	}
	if len(seen) < 4900 {
		t.Fatalf("too many duplicates: %d unique of 5000", len(seen))
	}
}

func TestAlphabetHasNoConfusingCharacters(t *testing.T) {
	for _, bad := range []rune{'0', 'O', '1', 'I', 'L'} {
		if strings.ContainsRune(CodeAlphabet, bad) {
			t.Fatalf("alphabet contains confusing character %q", bad)
		}
	}
}

func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{
		500 * 1000 * 1000:  "500 ميجا",
		1000 * 1000 * 1000: "1 جيجا",
	}
	for in, want := range cases {
		if got := FormatBytes(in); got != want {
			t.Fatalf("FormatBytes(%d) = %q, want %q", in, got, want)
		}
	}
}
