package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"2a-hotspot-cards/internal/cards"
	"2a-hotspot-cards/internal/mikrotik"
	"2a-hotspot-cards/internal/store"
)

type createBatchRequest struct {
	PackageID string `json:"package_id"`
	Qty       int    `json:"qty"`
	Trial     bool   `json:"trial"`
	Note      string `json:"note"`
}

type createBatchResponse struct {
	BatchID    int64  `json:"batch_id"`
	Qty        int    `json:"qty"`
	Written    int    `json:"written"`
	Failed     int    `json:"failed"`
	FirstError string `json:"first_error"`
	Mode       string `json:"mode"`
}

// createBatch generates the codes, writes each card on the router (or the mock)
// and records every card in the database.
func (a *App) createBatch(w http.ResponseWriter, r *http.Request) {
	var body createBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "طلب غير صالح")
		return
	}
	pkg, ok := a.Package(body.PackageID)
	if !ok {
		writeErr(w, 400, "باقة غير معروفة")
		return
	}
	if body.Qty < 1 || body.Qty > 1000 {
		writeErr(w, 400, "عدد الكروت لازم يكون بين 1 و 1000")
		return
	}
	rt, err := a.Router()
	if err != nil {
		writeErr(w, 503, "مفيش اتصال بالراوتر: "+err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(30+body.Qty)*time.Second)
	defer cancel()

	if err := rt.EnsureProfile(ctx, pkg.Profile, pkg.RateLimit); err != nil {
		writeErr(w, 502, err.Error())
		return
	}

	existing, err := rt.ListUsers(ctx)
	if err != nil {
		writeErr(w, 502, "قراءة كروت الراوتر: "+err.Error())
		return
	}
	taken := make(map[string]bool, len(existing))
	for _, u := range existing {
		taken[u.Name] = true
	}

	batchID, err := a.Store.CreateBatch(store.Batch{
		PackageID:  pkg.ID,
		Qty:        body.Qty,
		PriceEGP:   pkg.PriceEGP,
		IsTrial:    body.Trial,
		Note:       body.Note,
		RouterMode: rt.Mode(),
	})
	if err != nil {
		writeErr(w, 500, "حفظ الدفعة: "+err.Error())
		return
	}

	resp := createBatchResponse{BatchID: batchID, Qty: body.Qty, Mode: rt.Mode()}
	for i := 0; i < body.Qty; i++ {
		code, err := a.uniqueCode(taken)
		if err != nil {
			writeErr(w, 500, "توليد الكود: "+err.Error())
			return
		}
		taken[code] = true
		serial, err := a.Store.NextSerial()
		if err != nil {
			writeErr(w, 500, "رقم المسلسل: "+err.Error())
			return
		}
		u := mikrotik.HotspotUser{
			Name:            code,
			Password:        code,
			Profile:         pkg.Profile,
			LimitBytesTotal: pkg.LimitBytes,
			LimitUptime:     pkg.LimitUptime,
			Comment:         fmt.Sprintf("2A دفعة %d كارت %06d", batchID, serial),
		}
		werr := rt.AddUser(ctx, u)
		errMsg := ""
		if werr != nil {
			errMsg = werr.Error()
			resp.Failed++
			if resp.FirstError == "" {
				resp.FirstError = errMsg
			}
		} else {
			resp.Written++
		}
		if _, err := a.Store.AddCard(store.Card{
			BatchID:     batchID,
			Serial:      serial,
			Code:        code,
			PackageID:   pkg.ID,
			PriceEGP:    pkg.PriceEGP,
			OnRouter:    werr == nil,
			RouterError: errMsg,
		}); err != nil {
			writeErr(w, 500, "حفظ الكارت: "+err.Error())
			return
		}
	}
	a.Store.Log("batch", fmt.Sprintf("دفعة %d: %d كارت على %s", batchID, resp.Written, rt.Mode()))
	writeJSON(w, resp)
}

func (a *App) uniqueCode(taken map[string]bool) (string, error) {
	for i := 0; i < 50; i++ {
		code, err := cards.GenerateCode()
		if err != nil {
			return "", err
		}
		if taken[code] {
			continue
		}
		exists, err := a.Store.CodeExists(code)
		if err != nil {
			return "", err
		}
		if exists {
			continue
		}
		return code, nil
	}
	return "", fmt.Errorf("تعذر توليد كود غير مكرر")
}
