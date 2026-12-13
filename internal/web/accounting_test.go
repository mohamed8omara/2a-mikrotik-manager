package web

import (
	"testing"
	"time"

	"2a-hotspot-cards/internal/cards"
)

func testPackages() []cards.Package {
	return []cards.Package{
		{ID: "p500", Title: "500 ميجا / ساعتين", PriceEGP: 5, LimitBytes: 500 * 1000 * 1000, LimitUptime: "2h"},
		{ID: "p1g", Title: "1 جيجا / 3 ساعات", PriceEGP: 10, LimitBytes: 1000 * 1000 * 1000, LimitUptime: "3h"},
	}
}

func TestAccountingThreeFivesFourTens(t *testing.T) {
	now := time.Date(2026, 12, 13, 20, 0, 0, 0, time.Local)
	live := []LiveCard{
		{Code: "A1", PackageID: "p500", PriceEGP: 5, UsedBytes: 100, CreatedAt: now.Format(time.RFC3339), OpenedAt: now.Format(time.RFC3339)},
		{Code: "A2", PackageID: "p500", PriceEGP: 5, UsedBytes: 200, CreatedAt: now.Format(time.RFC3339), OpenedAt: now.Format(time.RFC3339)},
		{Code: "A3", PackageID: "p500", PriceEGP: 5, Uptime: "12m", CreatedAt: now.Format(time.RFC3339), OpenedAt: now.Format(time.RFC3339)},
		{Code: "B1", PackageID: "p1g", PriceEGP: 10, CreatedAt: now.Format(time.RFC3339)},
		{Code: "B2", PackageID: "p1g", PriceEGP: 10, CreatedAt: now.Format(time.RFC3339)},
		{Code: "B3", PackageID: "p1g", PriceEGP: 10, CreatedAt: now.Format(time.RFC3339)},
		{Code: "B4", PackageID: "p1g", PriceEGP: 10, CreatedAt: now.Format(time.RFC3339)},
	}
	acc := ComputeAccounting(live, testPackages(), now)

	if acc.Total != 7 || acc.TotalValue != 55 {
		t.Fatalf("total = %d cards / %d EGP, want 7 / 55", acc.Total, acc.TotalValue)
	}
	if acc.Opened != 3 || acc.OpenedValue != 15 {
		t.Fatalf("opened = %d / %d, want 3 / 15", acc.Opened, acc.OpenedValue)
	}
	if acc.InStock != 4 || acc.InStockValue != 40 {
		t.Fatalf("in stock = %d / %d, want 4 / 40", acc.InStock, acc.InStockValue)
	}
	if acc.OpenedValue+acc.InStockValue != acc.TotalValue {
		t.Fatalf("opened %d + stock %d != total %d", acc.OpenedValue, acc.InStockValue, acc.TotalValue)
	}
	if acc.TodayValue != 15 || acc.MonthValue != 15 {
		t.Fatalf("today %d month %d, want 15/15", acc.TodayValue, acc.MonthValue)
	}

	byID := map[string]AccountingPackage{}
	for _, p := range acc.ByPackage {
		byID[p.PackageID] = p
	}
	if byID["p500"].Opened != 3 || byID["p500"].OpenedValue != 15 {
		t.Fatalf("p500 line wrong: %+v", byID["p500"])
	}
	if byID["p1g"].InStock != 4 || byID["p1g"].InStockValue != 40 {
		t.Fatalf("p1g line wrong: %+v", byID["p1g"])
	}
}

func TestAccountingSaleDateFallsBackToCreatedAt(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.Local)
	lastMonth := time.Date(2026, 11, 5, 9, 0, 0, 0, time.Local)
	live := []LiveCard{
		{Code: "OLD1", PackageID: "p1g", PriceEGP: 10, UsedBytes: 5, CreatedAt: lastMonth.Format(time.RFC3339)},
	}
	acc := ComputeAccounting(live, testPackages(), now)
	if acc.Opened != 1 || acc.OpenedValue != 10 {
		t.Fatalf("opened wrong: %+v", acc)
	}
	if acc.TodayValue != 0 || acc.MonthValue != 0 {
		t.Fatalf("old card must not count as today/this month: today=%d month=%d", acc.TodayValue, acc.MonthValue)
	}
}

func TestCalculatorHundredAndHundred(t *testing.T) {
	capBytes := int64(300) * 1000 * 1000 * 1000
	res := CalcPackages(testPackages(), map[string]int{"p500": 100, "p1g": 100}, capBytes)
	if res.CardsTotal != 200 {
		t.Fatalf("cards = %d", res.CardsTotal)
	}
	wantUsed := int64(150) * 1000 * 1000 * 1000
	if res.UsedBytes != wantUsed {
		t.Fatalf("used = %d, want %d", res.UsedBytes, wantUsed)
	}
	if res.RemainingBytes != wantUsed {
		t.Fatalf("remaining = %d, want %d", res.RemainingBytes, wantUsed)
	}
	if res.Possible["p500"] != 300 || res.Possible["p1g"] != 150 {
		t.Fatalf("possible = %+v", res.Possible)
	}
}

func TestCalculatorOverCap(t *testing.T) {
	capBytes := int64(1) * 1000 * 1000 * 1000
	res := CalcPackages(testPackages(), map[string]int{"p500": 4}, capBytes)
	if res.OverBy != int64(1000)*1000*1000 {
		t.Fatalf("over_by = %d", res.OverBy)
	}
	if res.RemainingBytes != 0 {
		t.Fatalf("remaining should be 0, got %d", res.RemainingBytes)
	}
}
