// Package pdfsheet renders printable A4 sheets of hotspot cards.
package pdfsheet

import (
	"bytes"
	"fmt"

	"github.com/go-pdf/fpdf"

	"2a-hotspot-cards/internal/ar"
	"2a-hotspot-cards/internal/cards"
	"2a-hotspot-cards/internal/fonts"
)

// Card is one printed card.
type Card struct {
	Serial      int64
	Code        string
	PackageName string
	PriceEGP    int
	Details     string // e.g. "الحد 500 ميجا · المدة ساعتين · جهاز واحد"
}

// Sheet describes one print run.
type Sheet struct {
	BatchID int64
	Trial   bool
	Cards   []Card
}

const (
	perPage = 8
	marginX = 8.0
	marginY = 8.0
	gapX    = 4.0
	gapY    = 3.0
)

var (
	brandGreen = [3]int{15, 81, 50}
	softGray   = [3]int{242, 244, 243}
	midGray    = [3]int{120, 130, 125}
)

// Build renders the whole batch into a PDF file held in memory.
func Build(s Sheet) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(marginX, marginY, marginX)
	pdf.SetAutoPageBreak(false, 0)
	pdf.AddUTF8FontFromBytes("ar", "", fonts.ArabicRegular)
	pdf.AddUTF8FontFromBytes("ar", "B", fonts.ArabicBold)
	pdf.AddUTF8FontFromBytes("lat", "", fonts.LatinRegular)
	pdf.AddUTF8FontFromBytes("lat", "B", fonts.LatinBold)
	pdf.AddUTF8FontFromBytes("mono", "B", fonts.MonoBold)

	const cardW = (210 - 2*marginX - gapX) / 2  // 95
	const cardH = (297 - 2*marginY - 3*gapY) / 4 // 68

	if len(s.Cards) == 0 {
		pdf.AddPage()
	}
	for i, c := range s.Cards {
		pos := i % perPage
		if pos == 0 {
			pdf.AddPage()
			pageHeader(pdf, s, i/perPage+1)
		}
		col := pos % 2
		row := pos / 2
		x := marginX + float64(col)*(cardW+gapX)
		y := marginY + 10 + float64(row)*(cardH+gapY)
		drawCard(pdf, x, y, cardW, cardH, c, s)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func pageHeader(pdf *fpdf.Fpdf, s Sheet, page int) {
	right := fmt.Sprintf("دفعة رقم %d", s.BatchID)
	if s.Trial {
		right += " (كروت تجريبية)"
	}
	pdf.SetTextColor(midGray[0], midGray[1], midGray[2])
	drawText(pdf, marginX, 3.5, 194, 5, right, 8.5, "B", "R", false)
	drawText(pdf, marginX, 3.5, 194, 5, fmt.Sprintf("صفحة %d", page), 8.5, "", "L", false)
	pdf.SetDrawColor(215, 220, 217)
	pdf.SetLineWidth(0.2)
	pdf.Line(marginX, 9.2, 202, 9.2)
}

func drawCard(pdf *fpdf.Fpdf, x, y, w, h float64, c Card, s Sheet) {
	pdf.SetDrawColor(210, 216, 213)
	pdf.SetLineWidth(0.2)
	pdf.RoundedRect(x, y, w, h, 2, "1234", "D")

	// brand strip
	pdf.SetFillColor(brandGreen[0], brandGreen[1], brandGreen[2])
	pdf.RoundedRect(x, y, w, 9.5, 2, "12", "F")
	pdf.Rect(x, y+7, w, 2.5, "F")

	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("lat", "B", 13)
	pdf.SetXY(x+3.5, y+1.4)
	pdf.CellFormat(20, 6, "2A", "", 0, "L", false, 0, "")
	drawText(pdf, x+20, y+1.6, w-24, 6, "شبكة 2A · كروت الإنترنت", 8.5, "", "R", false)

	// package name
	pdf.SetTextColor(brandGreen[0], brandGreen[1], brandGreen[2])
	drawText(pdf, x+33, y+11, w-37, 6.5, c.PackageName, 11.5, "B", "R", false)

	// price badge
	pdf.SetFillColor(softGray[0], softGray[1], softGray[2])
	pdf.RoundedRect(x+4, y+11, 26, 7, 1.5, "1234", "F")
	pdf.SetTextColor(20, 25, 22)
	drawText(pdf, x+4, y+12, 26, 5, fmt.Sprintf("%d جنيه", c.PriceEGP), 10, "B", "C", false)

	// code box
	codeTop := y + 20.5
	pdf.SetFillColor(softGray[0], softGray[1], softGray[2])
	pdf.SetDrawColor(brandGreen[0], brandGreen[1], brandGreen[2])
	pdf.SetLineWidth(0.35)
	pdf.RoundedRect(x+4, codeTop, w-8, 17, 2, "1234", "DF")

	code := cards.SpacedCode(c.Code)
	size := 25.0
	pdf.SetFont("mono", "B", size)
	for pdf.GetStringWidth(code) > w-16 && size > 11 {
		size -= 1
		pdf.SetFont("mono", "B", size)
	}
	pdf.SetTextColor(15, 20, 18)
	pdf.SetXY(x+4, codeTop+3.2)
	pdf.CellFormat(w-8, 11, code, "", 0, "C", false, 0, "")

	// instructions
	pdf.SetTextColor(45, 52, 48)
	drawText(pdf, x+4, codeTop+18.6, w-8, 4.6, "اتصل بالواي فاي · افتح أي صفحة · اكتب الرقم في خانة الكارت", 7.8, "B", "C", false)

	// details
	if c.Details != "" {
		pdf.SetTextColor(midGray[0], midGray[1], midGray[2])
		drawText(pdf, x+4, codeTop+23.2, w-8, 4.4, c.Details, 7.2, "", "C", false)
	}

	// footer strip
	pdf.SetFillColor(softGray[0], softGray[1], softGray[2])
	pdf.RoundedRect(x, y+h-9.5, w, 9.5, 2, "34", "F")
	pdf.SetTextColor(midGray[0], midGray[1], midGray[2])
	drawText(pdf, x+4, y+h-7.6, w-8, 4.6, fmt.Sprintf("كارت رقم %06d", c.Serial), 7.2, "", "R", false)
	if s.Trial {
		pdf.SetTextColor(176, 84, 18)
		drawText(pdf, x+4, y+h-7.6, w-8, 4.6, "نسخة تجريبية", 7.2, "B", "L", false)
	} else {
		pdf.SetTextColor(brandGreen[0], brandGreen[1], brandGreen[2])
		drawText(pdf, x+4, y+h-7.6, w-8, 4.6, "احتفظ بالكارت", 7.2, "", "L", false)
	}
}

// isArabicRune reports whether a rune should be drawn with the Arabic font.
func isArabicRune(r rune) bool {
	return (r >= 0x0600 && r <= 0x06FF) || (r >= 0x0750 && r <= 0x077F) ||
		(r >= 0xFB50 && r <= 0xFDFF) || (r >= 0xFE70 && r <= 0xFEFF)
}

// drawText draws one line that may mix Arabic and Latin, switching fonts per
// run so Arabic gets the Arabic font and codes/numbers get the Latin one.
func drawText(pdf *fpdf.Fpdf, x, y, w, h float64, text string, size float64, style, align string, mono bool) {
	visual := []rune(ar.Bidi(text))
	if len(visual) == 0 {
		return
	}
	type run struct {
		arabic bool
		text   string
	}
	var runs []run
	for _, r := range visual {
		a := isArabicRune(r)
		if n := len(runs); n > 0 && runs[n-1].arabic == a {
			runs[n-1].text += string(r)
			continue
		}
		runs = append(runs, run{arabic: a, text: string(r)})
	}
	latin := "lat"
	if mono {
		latin = "mono"
	}
	widths := make([]float64, len(runs))
	total := 0.0
	for i, r := range runs {
		if r.arabic {
			pdf.SetFont("ar", style, size)
		} else {
			pdf.SetFont(latin, style, size)
		}
		widths[i] = pdf.GetStringWidth(r.text)
		total += widths[i]
	}
	cx := x
	switch align {
	case "R":
		cx = x + w - total
	case "C":
		cx = x + (w-total)/2
	}
	for i, r := range runs {
		if r.arabic {
			pdf.SetFont("ar", style, size)
		} else {
			pdf.SetFont(latin, style, size)
		}
		pdf.SetXY(cx, y)
		pdf.CellFormat(widths[i], h, r.text, "", 0, "L", false, 0, "")
		cx += widths[i]
	}
}
