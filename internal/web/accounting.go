package web

import (
	"context"
	"net/http"
	"time"

	"2a-hotspot-cards/internal/cards"
)

// AccountingPackage is the money line for one package.
type AccountingPackage struct {
	PackageID    string `json:"package_id"`
	Title        string `json:"title"`
	PriceEGP     int    `json:"price_egp"`
	Total        int    `json:"total"`
	TotalValue   int64  `json:"total_value"`
	Opened       int    `json:"opened"`
	OpenedValue  int64  `json:"opened_value"`
	InStock      int    `json:"in_stock"`
	InStockValue int64  `json:"in_stock_value"`
}

// Accounting answers "كام كارت طلع بكام، وباقي كام كارت".
type Accounting struct {
	Mode         string              `json:"mode"`
	Total        int                 `json:"total"`
	TotalValue   int64               `json:"total_value"`
	Opened       int                 `json:"opened"`
	OpenedValue  int64               `json:"opened_value"`
	InStock      int                 `json:"in_stock"`
	InStockValue int64               `json:"in_stock_value"`
	TodayValue   int64               `json:"today_value"`
	TodayOpened  int                 `json:"today_opened"`
	MonthValue   int64               `json:"month_value"`
	MonthOpened  int                 `json:"month_opened"`
	ByPackage    []AccountingPackage `json:"by_package"`
	AsOf         string              `json:"as_of"`
}

// isOpened applies the shop's rule: a card that has any traffic or whose time
// counter has started is sold; a card still at zero is stock in the drawer.
func isOpened(c LiveCard) bool {
	return c.UsedBytes > 0 || c.Uptime != "" || c.Active
}

// ComputeAccounting builds the money summary from the live cards.
func ComputeAccounting(live []LiveCard, pkgs []cards.Package, now time.Time) Accounting {
	acc := Accounting{AsOf: now.Format("2006-01-02 15:04")}
	perPkg := map[string]*AccountingPackage{}
	for _, p := range pkgs {
		perPkg[p.ID] = &AccountingPackage{PackageID: p.ID, Title: p.Title, PriceEGP: p.PriceEGP}
	}
	today := now.Format("2006-01-02")
	month := now.Format("2006-01")
	for _, c := range live {
		line := perPkg[c.PackageID]
		acc.Total++
		acc.TotalValue += int64(c.PriceEGP)
		if line != nil {
			line.Total++
			line.TotalValue += int64(c.PriceEGP)
		}
		if isOpened(c) {
			acc.Opened++
			acc.OpenedValue += int64(c.PriceEGP)
			if line != nil {
				line.Opened++
				line.OpenedValue += int64(c.PriceEGP)
			}
			// the sale date: when we first saw usage, else when the card was made
			at := c.OpenedAt
			if at == "" {
				at = c.CreatedAt
			}
			if t, err := time.Parse(time.RFC3339, at); err == nil {
				if t.Format("2006-01-02") == today {
					acc.TodayOpened++
					acc.TodayValue += int64(c.PriceEGP)
				}
				if t.Format("2006-01") == month {
					acc.MonthOpened++
					acc.MonthValue += int64(c.PriceEGP)
				}
			}
		} else {
			acc.InStock++
			acc.InStockValue += int64(c.PriceEGP)
			if line != nil {
				line.InStock++
				line.InStockValue += int64(c.PriceEGP)
			}
		}
	}
	for _, p := range pkgs {
		acc.ByPackage = append(acc.ByPackage, *perPkg[p.ID])
	}
	return acc
}

// handleAccounting serves the money summary and records the first time a card
// shows usage, so "sold today" and "sold this month" stay accurate.
func (a *App) handleAccounting(w http.ResponseWriter, r *http.Request) {
	rt, err := a.Router()
	if err != nil {
		writeErr(w, 503, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	users, err := rt.ListUsers(ctx)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	sessions, err := rt.ActiveSessions(ctx)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	dbc, err := a.Store.AllCards(5000)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	live := buildLiveCards(dbc, users, sessions, a.Packages)
	now := time.Now()
	for i := range live {
		if live[i].OpenedAt == "" && isOpened(live[i]) {
			ts := now.Format(time.RFC3339)
			if err := a.Store.SetCardOpened(live[i].Code, ts); err == nil {
				live[i].OpenedAt = ts
			}
		}
	}
	acc := ComputeAccounting(live, a.Packages, now)
	acc.Mode = rt.Mode()
	writeJSON(w, acc)
}
