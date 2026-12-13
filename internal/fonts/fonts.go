// Package fonts embeds the fonts used by the printed cards so the program is
// one single .exe with no external files.
package fonts

import _ "embed"

//go:embed NotoSansArabic-Regular.ttf
var ArabicRegular []byte

//go:embed NotoSansArabic-Bold.ttf
var ArabicBold []byte

//go:embed NotoSans-Regular.ttf
var LatinRegular []byte

//go:embed NotoSans-Bold.ttf
var LatinBold []byte

//go:embed DejaVuSansMono-Bold.ttf
var MonoBold []byte
