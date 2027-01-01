package web

import (
	"encoding/json"
	"net/http"

	"2a-hotspot-cards/internal/config"
)

// handleSettings saves the package quota used by the reports and the
// calculator. These are the only numbers the reports need from the user.
func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "طريقة غير مسموحة")
		return
	}
	var body struct {
		PackageCapGB    float64 `json:"package_cap_gb"`
		LowQuotaPercent int     `json:"low_quota_percent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "طلب غير صالح")
		return
	}
	a.mu.Lock()
	if body.PackageCapGB > 0 {
		a.cfg.PackageCapBytes = int64(body.PackageCapGB * 1000 * 1000 * 1000)
	}
	if body.LowQuotaPercent > 0 && body.LowQuotaPercent < 100 {
		a.cfg.LowQuotaPercent = body.LowQuotaPercent
	}
	cfg := a.cfg
	a.mu.Unlock()
	if err := config.Save(a.CfgPath, cfg); err != nil {
		writeErr(w, 500, "حفظ الإعدادات: "+err.Error())
		return
	}
	a.handleState(w, r)
}
