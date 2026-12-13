package main

import (
	"fmt"
	"os"

	"2a-hotspot-cards/internal/pdfsheet"
)

func main() {
	var list []pdfsheet.Card
	codes := []string{"K7M2QP4X", "B9TR5NY3", "W4ZK8MC6", "H6DP3XQ9", "N2VF7LSA", "T8QK4BWM", "R3XC9DNY", "M5JZ2KPD", "K4NB7WQR", "P9XM3TVY"}
	for i, code := range codes {
		name, details := "500 ميجا / ساعتين", "الحد 500 ميجا · المدة ساعتين · جهاز واحد"
		price := 5
		if i >= 5 {
			name, details, price = "1 جيجا / 3 ساعات", "الحد 1 جيجا · المدة 3 ساعات · جهاز واحد", 10
		}
		list = append(list, pdfsheet.Card{Serial: int64(101 + i), Code: code, PackageName: name, PriceEGP: price, Details: details})
	}
	out, err := pdfsheet.Build(pdfsheet.Sheet{BatchID: 12, Cards: list})
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("/tmp/sample.pdf", out, 0o644); err != nil {
		panic(err)
	}
	fmt.Println("wrote /tmp/sample.pdf", len(out))
}
