package web

import (
	"context"
	"net/http"
	"time"

	"2a-hotspot-cards/internal/discovery"
)

// handleDiscover looks for MikroTik routers on the network the laptop is on.
// It exists because typing an address is a guess for most people: the program
// can look first and then say plainly what it saw.
func (a *App) handleDiscover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "طريقة غير مسموحة")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 14*time.Second)
	defer cancel()

	a.mu.Lock()
	host := a.cfg.Router.Host
	mode := a.cfg.Mode
	a.mu.Unlock()

	// The address he used last time is tried first, even when it is on a
	// different network than the laptop.
	res := discovery.Discover(ctx, 6*time.Second, host)
	for i := range res.Devices {
		res.Devices[i].Current = res.Devices[i].Address == host
	}
	if mode == "mock" && len(res.Devices) > 0 {
		res.Note = "لقينا " + itoa(len(res.Devices)) + " جهاز. البرنامج دلوقتي على «وضع تجربة» — اختار «راوتر حقيقي» فوق عشان يتصل."
	}
	a.Store.Log("discover", "بحث على الشبكة: "+itoa(len(res.Devices))+" جهاز")
	writeJSON(w, res)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
