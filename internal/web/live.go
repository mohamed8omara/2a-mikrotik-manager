package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"2a-hotspot-cards/internal/cards"
	"2a-hotspot-cards/internal/mikrotik"
	"2a-hotspot-cards/internal/store"
)

// LiveCard is one card as it stands right now: what the shop has in the drawer,
// what the router says about it, and what the customer has used.
type LiveCard struct {
	Code          string `json:"code"`
	Serial        int64  `json:"serial"`
	PackageID     string `json:"package_id"`
	PriceEGP      int    `json:"price_egp"`
	CreatedAt     string `json:"created_at"`
	OnRouter      bool   `json:"on_router"`
	Disabled      bool   `json:"disabled"`
	ExtraBytes    int64  `json:"extra_bytes"`
	CustomerName  string `json:"customer_name"`
	CustomerPhone string `json:"customer_phone"`
	OpenedAt      string `json:"opened_at"`
	LimitBytes    int64  `json:"limit_bytes"`
	UsedBytes     int64  `json:"used_bytes"`
	Remaining     int64  `json:"remaining_bytes"`
	LimitUptime   string `json:"limit_uptime"`
	Uptime        string `json:"uptime"`
	Active        bool   `json:"active"`
	Address       string `json:"address"`
	MAC           string `json:"mac"`
	State         string `json:"state"`
}

const (
	StateNew      = "new"
	StateActive   = "active"
	StateIdle     = "idle"
	StateFinished = "finished"
	StateDisabled = "disabled"
	StateMissing  = "missing"
)

// buildLiveCards merges the database with the router state.
func buildLiveCards(dbCards []store.Card, users []mikrotik.HotspotUser, sessions []mikrotik.ActiveSession, pkgs []cards.Package) []LiveCard {
	byName := make(map[string]mikrotik.HotspotUser, len(users))
	for _, u := range users {
		byName[u.Name] = u
	}
	active := make(map[string]mikrotik.ActiveSession, len(sessions))
	for _, s := range sessions {
		active[s.User] = s
	}
	pkgByID := make(map[string]cards.Package, len(pkgs))
	for _, p := range pkgs {
		pkgByID[p.ID] = p
	}
	out := make([]LiveCard, 0, len(dbCards))
	for _, c := range dbCards {
		lc := LiveCard{
			Code:          c.Code,
			Serial:        c.Serial,
			PackageID:     c.PackageID,
			PriceEGP:      c.PriceEGP,
			CreatedAt:     c.CreatedAt,
			OnRouter:      c.OnRouter,
			Disabled:      c.Disabled,
			ExtraBytes:    c.ExtraBytes,
			CustomerName:  c.CustomerName,
			CustomerPhone: c.CustomerPhone,
			OpenedAt:      c.OpenedAt,
			LimitUptime:   pkgByID[c.PackageID].LimitUptime,
			LimitBytes:    pkgByID[c.PackageID].LimitBytes,
		}
		u, onRouter := byName[c.Code]
		lc.OnRouter = onRouter
		if onRouter {
			if u.LimitBytesTotal > 0 {
				lc.LimitBytes = u.LimitBytesTotal
			}
			if u.LimitUptime != "" {
				lc.LimitUptime = u.LimitUptime
			}
			lc.UsedBytes = u.Used()
			lc.Uptime = u.Uptime
			lc.Disabled = u.Disabled
		}
		if s, ok := active[c.Code]; ok {
			lc.Active = true
			lc.Address = s.Address
			lc.MAC = s.MAC
			if s.Uptime != "" {
				lc.Uptime = s.Uptime
			}
			if s.BytesIn+s.BytesOut > lc.UsedBytes {
				lc.UsedBytes = s.BytesIn + s.BytesOut
			}
		}
		lc.Remaining = lc.LimitBytes - lc.UsedBytes
		if lc.Remaining < 0 {
			lc.Remaining = 0
		}
		switch {
		case !lc.OnRouter:
			lc.State = StateMissing
		case lc.Disabled:
			lc.State = StateDisabled
		case lc.Active:
			lc.State = StateActive
		case lc.LimitBytes > 0 && lc.UsedBytes >= lc.LimitBytes:
			lc.State = StateFinished
		case lc.UsedBytes == 0:
			lc.State = StateNew
		default:
			lc.State = StateIdle
		}
		out = append(out, lc)
	}
	return out
}

func (a *App) handleLiveCards(w http.ResponseWriter, r *http.Request) {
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
	dbc, err := a.Store.AllCards(2000)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	live := buildLiveCards(dbc, users, sessions, a.Packages)
	writeJSON(w, map[string]any{
		"cards":        live,
		"mode":         rt.Mode(),
		"router_users": len(users),
		"active":       len(sessions),
	})
}

// handleCardExtend adds data (and optionally time) to one card on the router.
func (a *App) handleCardExtend(w http.ResponseWriter, r *http.Request, code string) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "طريقة غير مسموحة")
		return
	}
	var body struct {
		Bytes   int64 `json:"bytes"`
		Minutes int   `json:"minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "طلب غير صالح")
		return
	}
	if body.Bytes <= 0 && body.Minutes <= 0 {
		writeErr(w, 400, "حدد ميجا أو دقايق للتمديد")
		return
	}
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
	var target *mikrotik.HotspotUser
	for i := range users {
		if users[i].Name == code {
			target = &users[i]
			break
		}
	}
	if target == nil {
		writeErr(w, 404, "الكارت مش موجود على الراوتر — متعرفش تمدده")
		return
	}
	newLimit := target.LimitBytesTotal + body.Bytes
	newUptime := target.LimitUptime
	if body.Minutes > 0 {
		newUptime = cards.FormatUptime(cards.ParseUptime(target.LimitUptime) + time.Duration(body.Minutes)*time.Minute)
	}
	if err := rt.SetUserLimits(ctx, code, newLimit, newUptime); err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	if body.Bytes > 0 {
		a.Store.AddCardExtraBytes(code, body.Bytes)
	}
	a.Store.Log("card_extend", fmt.Sprintf("تمديد الكارت %s: +%s، الحد الجديد %s", code, cards.FormatBytes(body.Bytes), cards.FormatBytes(newLimit)))
	writeJSON(w, map[string]any{"ok": true, "limit_bytes": newLimit, "limit_uptime": newUptime})
}

// handleCardCustomer stores the buyer's name and phone.
func (a *App) handleCardCustomer(w http.ResponseWriter, r *http.Request, code string) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "طريقة غير مسموحة")
		return
	}
	var body struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "طلب غير صالح")
		return
	}
	if err := a.Store.SetCardCustomer(code, strings.TrimSpace(body.Name), strings.TrimSpace(body.Phone)); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	a.Store.Log("card_customer", "بيانات زبون للكارت "+code)
	writeJSON(w, map[string]any{"ok": true})
}

// handleMockUsage fabricates traffic in mock mode so the dashboard can be seen
// working without a router.
func (a *App) handleMockUsage(w http.ResponseWriter, r *http.Request) {
	rt, err := a.Router()
	if err != nil {
		writeErr(w, 503, err.Error())
		return
	}
	sim, ok := rt.(mikrotik.UsageSimulator)
	if !ok {
		writeErr(w, 400, "محاكاة الاستخدام متاحة في وضع التجربة بس")
		return
	}
	if err := sim.SimulateUsage(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	a.Store.Log("mock_usage", "محاكاة استخدام في وضع التجربة")
	writeJSON(w, map[string]any{"ok": true})
}

// ---- reports ----

type ReportPackageLine struct {
	PackageID string `json:"package_id"`
	Title     string `json:"title"`
	Count     int    `json:"count"`
	RevenueEG int64  `json:"revenue_egp"`
}

type Report struct {
	Period           string              `json:"period"`
	From             string              `json:"from"`
	RevenueEG        int64               `json:"revenue_egp"`
	CardsSold        int                 `json:"cards_sold"`
	ByPackage        []ReportPackageLine `json:"by_package"`
	InDrawer         int                 `json:"in_drawer"`
	ActiveNow        int                 `json:"active_now"`
	Finished         int                 `json:"finished"`
	Disabled         int                 `json:"disabled"`
	AvgUsedBytes     int64               `json:"avg_used_bytes"`
	TopConsumerCode  string              `json:"top_consumer_code"`
	TopConsumerBytes int64               `json:"top_consumer_bytes"`
	CapBytes         int64               `json:"cap_bytes"`
	ConsumedBytes    int64               `json:"consumed_bytes"`
	RemainingBytes   int64               `json:"remaining_bytes"`
	RemainingPercent float64             `json:"remaining_percent"`
	LowQuota         bool                `json:"low_quota"`
	LowQuotaPercent  int                 `json:"low_quota_percent"`
}

func periodStart(period string) time.Time {
	now := time.Now()
	switch period {
	case "today":
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	case "week":
		return now.AddDate(0, 0, -7)
	case "month":
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	default:
		return time.Date(2000, 1, 1, 0, 0, 0, 0, now.Location())
	}
}

func (a *App) handleReport(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "today"
	}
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
	all, err := a.Store.AllCards(5000)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	live := buildLiveCards(all, users, sessions, a.Packages)

	from := periodStart(period)
	rep := Report{
		Period:          period,
		From:            from.Format("2006-01-02 15:04"),
		CapBytes:        a.PackageCapBytes(),
		LowQuotaPercent: a.LowQuotaPercent(),
	}
	perPkg := map[string]*ReportPackageLine{}
	for _, p := range a.Packages {
		perPkg[p.ID] = &ReportPackageLine{PackageID: p.ID, Title: p.Title}
	}
	for _, c := range live {
		// money in the period comes from cards that were actually opened
		if isOpened(c) {
			at := c.OpenedAt
			if at == "" {
				at = c.CreatedAt
			}
			if t, err := time.Parse(time.RFC3339, at); err == nil && !t.Before(from) {
				rep.CardsSold++
				rep.RevenueEG += int64(c.PriceEGP)
				if line, ok := perPkg[c.PackageID]; ok {
					line.Count++
					line.RevenueEG += int64(c.PriceEGP)
				}
			}
		}
		rep.ConsumedBytes += c.UsedBytes
		switch c.State {
		case StateNew:
			rep.InDrawer++
		case StateActive:
			rep.ActiveNow++
		case StateFinished:
			rep.Finished++
		case StateDisabled:
			rep.Disabled++
		}
		if c.UsedBytes > rep.TopConsumerBytes {
			rep.TopConsumerBytes = c.UsedBytes
			rep.TopConsumerCode = c.Code
		}
	}
	if len(live) > 0 {
		rep.AvgUsedBytes = rep.ConsumedBytes / int64(len(live))
	}
	for _, p := range a.Packages {
		rep.ByPackage = append(rep.ByPackage, *perPkg[p.ID])
	}
	rep.RemainingBytes = rep.CapBytes - rep.ConsumedBytes
	if rep.RemainingBytes < 0 {
		rep.RemainingBytes = 0
	}
	if rep.CapBytes > 0 {
		rep.RemainingPercent = float64(rep.RemainingBytes) / float64(rep.CapBytes) * 100
		rep.LowQuota = rep.RemainingPercent <= float64(rep.LowQuotaPercent)
	}
	writeJSON(w, rep)
}

// ---- package calculator ----

type CalcRequest struct {
	Counts map[string]int `json:"counts"`
	CapGB  float64        `json:"cap_gb"`
}

type CalcResult struct {
	CapBytes        int64            `json:"cap_bytes"`
	UsedBytes       int64            `json:"used_bytes"`
	RemainingBytes  int64            `json:"remaining_bytes"`
	CardsTotal      int              `json:"cards_total"`
	Possible        map[string]int   `json:"possible"`
	OverBy          int64            `json:"over_by"`
	PerPackageBytes map[string]int64 `json:"per_package_bytes"`
}

// CalcPackages answers "لو طبعت كذا كارت، هياخدوا كام من الباقة وفاضل كام".
func CalcPackages(pkgs []cards.Package, counts map[string]int, capBytes int64) CalcResult {
	res := CalcResult{
		CapBytes:        capBytes,
		Possible:        map[string]int{},
		PerPackageBytes: map[string]int64{},
	}
	for _, p := range pkgs {
		n := counts[p.ID]
		res.CardsTotal += n
		used := int64(n) * p.LimitBytes
		res.PerPackageBytes[p.ID] = used
		res.UsedBytes += used
	}
	res.RemainingBytes = capBytes - res.UsedBytes
	if res.RemainingBytes < 0 {
		res.OverBy = -res.RemainingBytes
		res.RemainingBytes = 0
	}
	for _, p := range pkgs {
		if p.LimitBytes > 0 {
			res.Possible[p.ID] = int(res.RemainingBytes / p.LimitBytes)
		}
	}
	return res
}

func (a *App) handleCalculator(w http.ResponseWriter, r *http.Request) {
	var body CalcRequest
	if r.Method == http.MethodPost {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, "طلب غير صالح")
			return
		}
	}
	capBytes := a.PackageCapBytes()
	if body.CapGB > 0 {
		capBytes = int64(body.CapGB * 1000 * 1000 * 1000)
	}
	if body.Counts == nil {
		body.Counts = map[string]int{}
	}
	res := CalcPackages(a.Packages, body.Counts, capBytes)
	writeJSON(w, map[string]any{"result": res, "packages": a.Packages})
}

// PackageCapBytes is the internet quota the shop buys per month (300 GB by
// default), used by the reports and the calculator.
func (a *App) PackageCapBytes() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.PackageCapBytes > 0 {
		return a.cfg.PackageCapBytes
	}
	return int64(300) * 1000 * 1000 * 1000
}

func (a *App) LowQuotaPercent() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.LowQuotaPercent > 0 {
		return a.cfg.LowQuotaPercent
	}
	return 15
}
