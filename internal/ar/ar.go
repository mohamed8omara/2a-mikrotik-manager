// Package ar converts logical-order Arabic text into presentation forms in
// visual order, so it can be drawn with a plain glyph-per-codepoint PDF
// writer that has no OpenType shaping engine.
package ar

import "strings"

// form holds the four contextual shapes of a letter:
// isolated, final, initial, medial. A zero value means "not available".
type form [4]rune

const (
	fIsolated = 0
	fFinal    = 1
	fInitial  = 2
	fMedial   = 3
)

var letters = map[rune]form{
	'\u0621': {0xFE80, 0, 0, 0},                         // ء
	'\u0622': {0xFE81, 0xFE82, 0, 0},                    // آ
	'\u0623': {0xFE83, 0xFE84, 0, 0},                    // أ
	'\u0624': {0xFE85, 0xFE86, 0, 0},                    // ؤ
	'\u0625': {0xFE87, 0xFE88, 0, 0},                    // إ
	'\u0626': {0xFE89, 0xFE8A, 0xFE8B, 0xFE8C},          // ئ
	'\u0627': {0xFE8D, 0xFE8E, 0, 0},                    // ا
	'\u0628': {0xFE8F, 0xFE90, 0xFE91, 0xFE92},          // ب
	'\u0629': {0xFE93, 0xFE94, 0, 0},                    // ة
	'\u062A': {0xFE95, 0xFE96, 0xFE97, 0xFE98},          // ت
	'\u062B': {0xFE99, 0xFE9A, 0xFE9B, 0xFE9C},          // ث
	'\u062C': {0xFE9D, 0xFE9E, 0xFE9F, 0xFEA0},          // ج
	'\u062D': {0xFEA1, 0xFEA2, 0xFEA3, 0xFEA4},          // ح
	'\u062E': {0xFEA5, 0xFEA6, 0xFEA7, 0xFEA8},          // خ
	'\u062F': {0xFEA9, 0xFEAA, 0, 0},                    // د
	'\u0630': {0xFEAB, 0xFEAC, 0, 0},                    // ذ
	'\u0631': {0xFEAD, 0xFEAE, 0, 0},                    // ر
	'\u0632': {0xFEAF, 0xFEB0, 0, 0},                    // ز
	'\u0633': {0xFEB1, 0xFEB2, 0xFEB3, 0xFEB4},          // س
	'\u0634': {0xFEB5, 0xFEB6, 0xFEB7, 0xFEB8},          // ش
	'\u0635': {0xFEB9, 0xFEBA, 0xFEBB, 0xFEBC},          // ص
	'\u0636': {0xFEBD, 0xFEBE, 0xFEBF, 0xFEC0},          // ض
	'\u0637': {0xFEC1, 0xFEC2, 0xFEC3, 0xFEC4},          // ط
	'\u0638': {0xFEC5, 0xFEC6, 0xFEC7, 0xFEC8},          // ظ
	'\u0639': {0xFEC9, 0xFECA, 0xFECB, 0xFECC},          // ع
	'\u063A': {0xFECD, 0xFECE, 0xFECF, 0xFED0},          // غ
	'\u0641': {0xFED1, 0xFED2, 0xFED3, 0xFED4},          // ف
	'\u0642': {0xFED5, 0xFED6, 0xFED7, 0xFED8},          // ق
	'\u0643': {0xFED9, 0xFEDA, 0xFEDB, 0xFEDC},          // ك
	'\u0644': {0xFEDD, 0xFEDE, 0xFEDF, 0xFEE0},          // ل
	'\u0645': {0xFEE1, 0xFEE2, 0xFEE3, 0xFEE4},          // م
	'\u0646': {0xFEE5, 0xFEE6, 0xFEE7, 0xFEE8},          // ن
	'\u0647': {0xFEE9, 0xFEEA, 0xFEEB, 0xFEEC},          // ه
	'\u0648': {0xFEED, 0xFEEE, 0, 0},                    // و
	'\u0649': {0xFEEF, 0xFEF0, 0, 0},                    // ى
	'\u064A': {0xFEF1, 0xFEF2, 0xFEF3, 0xFEF4},          // ي
	'\u0671': {0xFB50, 0xFB51, 0, 0},                    // ٱ
	'\u067E': {0xFB56, 0xFB57, 0xFB58, 0xFB59},          // پ
	'\u0686': {0xFB7A, 0xFB7B, 0xFB7C, 0xFB7D},          // چ
	'\u0698': {0xFB8A, 0xFB8B, 0, 0},                    // ژ
	'\u06A9': {0xFB8E, 0xFB8F, 0xFB90, 0xFB91},          // ک
	'\u06AF': {0xFB92, 0xFB93, 0xFB94, 0xFB95},          // گ
	'\u06CC': {0xFBFC, 0xFBFD, 0xFBFE, 0xFBFF},          // ی
}

// lamAlef maps alef variants to the lam-alef ligature (isolated, final).
var lamAlef = map[rune][2]rune{
	'\u0622': {0xFEF5, 0xFEF6},
	'\u0623': {0xFEF7, 0xFEF8},
	'\u0625': {0xFEF9, 0xFEFA},
	'\u0627': {0xFEFB, 0xFEFC},
}

// dualJoining reports whether a letter can connect to the following letter.
func dualJoining(r rune) bool {
	f, ok := letters[r]
	return ok && f[fInitial] != 0
}

// joinsBack reports whether a letter accepts a connection from the previous
// letter (it has a final or medial form).
func joinsBack(r rune) bool {
	f, ok := letters[r]
	return ok && (f[fFinal] != 0 || f[fMedial] != 0)
}

func isArabicLetter(r rune) bool {
	if _, ok := letters[r]; ok {
		return true
	}
	// Harakat, tatweel, and Arabic punctuation still count as Arabic for the
	// purpose of direction detection.
	return (r >= 0x0600 && r <= 0x06FF) || (r >= 0x0750 && r <= 0x077F) || (r >= 0xFB50 && r <= 0xFEFC)
}

func isTransparent(r rune) bool {
	// Diacritics do not break a connection between two letters.
	return (r >= 0x064B && r <= 0x065F) || r == 0x0670 || r == 0x0640
}

// shape applies contextual forms to a single Arabic run in logical order.
// The result stays in logical order; Bidi() does the reordering.
func shape(runes []rune) []rune {
	out := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		f, ok := letters[r]
		if !ok {
			out = append(out, r)
			continue
		}

		// previous letter that can connect forward
		prevDual := false
		for j := i - 1; j >= 0; j-- {
			if isTransparent(runes[j]) {
				continue
			}
			prevDual = dualJoining(runes[j])
			break
		}
		// next letter that accepts a connection
		nextJoins := false
		var next rune
		for j := i + 1; j < len(runes); j++ {
			if isTransparent(runes[j]) {
				continue
			}
			next = runes[j]
			nextJoins = joinsBack(next)
			break
		}

		// lam + alef ligature
		if r == '\u0644' && nextJoins {
			if lig, ok := lamAlef[next]; ok {
				if prevDual {
					out = append(out, lig[1])
				} else {
					out = append(out, lig[0])
				}
				// skip the alef, and any transparent marks after it
				j := i + 1
				for j < len(runes) && (runes[j] == next || isTransparent(runes[j])) {
					j++
				}
				i = j - 1
				continue
			}
		}

		switch {
		case prevDual && nextJoins && f[fMedial] != 0:
			out = append(out, f[fMedial])
		case prevDual && f[fFinal] != 0:
			out = append(out, f[fFinal])
		case nextJoins && f[fInitial] != 0:
			out = append(out, f[fInitial])
		case f[fIsolated] != 0:
			out = append(out, f[fIsolated])
		default:
			out = append(out, r)
		}
	}
	return out
}

type segKind int

const (
	segRTL segKind = iota
	segLTR
	segNeutral
)

func kindOf(r rune) segKind {
	if isArabicLetter(r) {
		return segRTL
	}
	switch {
	case r >= '0' && r <= '9', r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z',
		r >= 0x0660 && r <= 0x0669: // Arabic-Indic digits
		return segLTR
	}
	// Everything else (spaces, punctuation, brackets, bullets) is neutral and
	// takes its direction from the surrounding text.
	return segNeutral
}

// Bidi shapes and reorders one line of logical-order text into visual order
// for a right-to-left base direction.
func Bidi(s string) string {
	return bidi(s, true)
}

// BidiLTR is Bidi with a left-to-right base direction (Arabic runs still read
// right to left inside the line).
func BidiLTR(s string) string {
	return bidi(s, false)
}

func bidi(s string, baseRTL bool) string {
	runes := []rune(s)
	// shape each maximal Arabic run in place
	var shaped []rune
	start := -1
	flush := func(end int) {
		if start >= 0 {
			shaped = append(shaped, shape(runes[start:end])...)
			start = -1
		}
	}
	for i, r := range runes {
		if isArabicLetter(r) {
			if start < 0 {
				start = i
			}
			continue
		}
		flush(i)
		shaped = append(shaped, r)
	}
	flush(len(runes))

	// build segments
	type seg struct {
		k    segKind
		text []rune
	}
	var segs []seg
	for _, r := range shaped {
		k := kindOf(r)
		if n := len(segs); n > 0 && segs[n-1].k == k {
			segs[n-1].text = append(segs[n-1].text, r)
			continue
		}
		segs = append(segs, seg{k: k, text: []rune{r}})
	}
	// resolve neutrals against their neighbours
	for i := range segs {
		if segs[i].k != segNeutral {
			continue
		}
		prev, next := segNeutral, segNeutral
		if i > 0 {
			prev = segs[i-1].k
		}
		if i+1 < len(segs) {
			next = segs[i+1].k
		}
		switch {
		case prev == next:
			segs[i].k = prev
		case prev != segNeutral:
			segs[i].k = prev
		default:
			segs[i].k = next
		}
	}

	var out []rune
	// A right-to-left run is emitted back to front. Paired punctuation needs
	// no glyph mirroring: reversal alone puts an opening bracket on the right
	// side of the text it opens.
	emitRTL := func(runes []rune) {
		for j := len(runes) - 1; j >= 0; j-- {
			out = append(out, runes[j])
		}
	}
	if baseRTL {
		for i := len(segs) - 1; i >= 0; i-- {
			if segs[i].k == segRTL {
				emitRTL(segs[i].text)
			} else {
				out = append(out, segs[i].text...)
			}
		}
	} else {
		for i := 0; i < len(segs); i++ {
			if segs[i].k == segRTL {
				emitRTL(segs[i].text)
			} else {
				out = append(out, segs[i].text...)
			}
		}
	}
	return strings.TrimSpace(string(out))
}
