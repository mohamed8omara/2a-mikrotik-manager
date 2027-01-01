package web

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"2a-hotspot-cards/internal/cards"
	"2a-hotspot-cards/internal/config"
	"2a-hotspot-cards/internal/discovery"
	"2a-hotspot-cards/internal/mikrotik"
	"2a-hotspot-cards/internal/pdfsheet"
	"2a-hotspot-cards/internal/secret"
	"2a-hotspot-cards/internal/store"
)

// Version is the program version shown in the UI.
const Version = "0.1.5"

//go:embed static
var staticFS embed.FS

// App is the running program: settings, database, router link and HTTP API.
type App struct {
	DataDir  string
	CfgPath  string
	Store    *store.Store
	Packages []cards.Package

	mu       sync.Mutex
	cfg      config.Config
	router   mikrotik.Router
	info     *mikrotik.Info
	lastErr  string
	mockPath string
}

// New wires everything together and opens the router link for the saved mode.
func New(dataDir string) (*App, error) {
	a := &App{DataDir: dataDir}
	a.CfgPath = dataDir + "/config.json"
	cfg, err := config.Load(a.CfgPath)
	if err != nil {
		return nil, err
	}
	// the password lives encrypted in the file; keep the clear value in memory
	if pw, derr := config.DecryptPassword(cfg); derr == nil && pw != "" {
		cfg.Router.Password = pw
	}
	a.cfg = cfg
	st, err := store.Open(dataDir + "/2a.db")
	if err != nil {
		return nil, fmt.Errorf("فتح قاعدة البيانات: %w", err)
	}
	a.Store = st
	pkgs, err := cards.LoadPackages(dataDir + "/packages.json")
	if err != nil {
		return nil, err
	}
	a.Packages = pkgs
	a.mockPath = dataDir + "/mock-router.json"
	a.connect()
	return a, nil
}

// connect opens the router link for the configured mode.
func (a *App) connect() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.router != nil {
		a.router.Close()
		a.router = nil
	}
	a.info = nil
	a.lastErr = ""
	if a.cfg.Mode == "mock" {
		m, err := mikrotik.NewMock(a.mockPath)
		if err != nil {
			a.lastErr = err.Error()
			return
		}
		a.router = m
		info, err := m.Test(context.Background())
		if err != nil {
			a.lastErr = err.Error()
			return
		}
		a.info = info
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(a.cfg.Router.TimeoutSec+5)*time.Second)
	defer cancel()
	cl, err := mikrotik.Dial(ctx, a.cfg.Router)
	if err != nil {
		a.lastErr = err.Error()
		if hint := discovery.SubnetHint(a.cfg.Router.Host); hint != "" {
			a.lastErr += " — " + hint
		}
		return
	}
	info, err := cl.Test(ctx)
	if err != nil {
		a.lastErr = err.Error()
		cl.Close()
		return
	}
	a.router = cl
	a.info = info
}

// Router returns the active router link, or an error if there is none.
func (a *App) Router() (mikrotik.Router, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.router == nil {
		msg := friendlyError(a.cfg.Router.Host, a.cfg.Mode, a.lastErr)
		if msg == "" {
			msg = "مفيش اتصال بالراوتر — افتح «الاتصال» ووصّل البرنامج بالراوتر الأول."
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return a.router, nil
}

func (a *App) Package(id string) (cards.Package, bool) {
	for _, p := range a.Packages {
		if p.ID == id {
			return p, true
		}
	}
	return cards.Package{}, false
}

// Details is the small print line on a card.
func (a *App) Details(p cards.Package) string {
	return fmt.Sprintf("الحد %s · المدة %s · جهاز واحد", cards.FormatBytes(p.LimitBytes), cards.UptimeLabel(p.LimitUptime))
}

// passwordStoreLabel tells the settings screen how the password is kept.
func passwordStoreLabel() string {
	if secret.Available() {
		return "dpapi"
	}
	return "memory"
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", a.handleState)
	mux.HandleFunc("/api/connect", a.handleConnect)
	mux.HandleFunc("/api/probe", a.handleProbe)
	mux.HandleFunc("/api/discover", a.handleDiscover)
	mux.HandleFunc("/api/settings", a.handleSettings)
	mux.HandleFunc("/api/sessions", a.handleSessions)
	mux.HandleFunc("/api/batches", a.handleBatches)
	mux.HandleFunc("/api/batches/", a.handleBatchDetail)
	mux.HandleFunc("/api/cards", a.handleCards)
	mux.HandleFunc("/api/cards/", a.handleCardAction)
	mux.HandleFunc("/api/events", a.handleEvents)
	mux.HandleFunc("/api/live-cards", a.handleLiveCards)
	mux.HandleFunc("/api/reports", a.handleReport)
	mux.HandleFunc("/api/accounting", a.handleAccounting)
	mux.HandleFunc("/api/calculator", a.handleCalculator)
	mux.HandleFunc("/api/mock/usage", a.handleMockUsage)
	mux.HandleFunc("/api/print/", a.handlePrint)
	mux.HandleFunc("/", a.handleStatic)
	return mux
}

type stateResponse struct {
	Mode      string          `json:"mode"`
	Info      *mikrotik.Info  `json:"info"`
	LastError string          `json:"last_error"`
	Packages  []cards.Package `json:"packages"`
	Stats     store.Stats     `json:"stats"`
	DataDir   string          `json:"data_dir"`
	Version   string          `json:"version"`
	Router    routerView      `json:"router"`
	// ErrorAction is a single sentence telling the user what to do now.
	ErrorAction string `json:"error_action"`
	Connected   bool   `json:"connected"`
	// password handling for the settings screen
	PasswordSaved bool   `json:"password_saved"` // survives a restart
	PasswordSet   bool   `json:"password_set"`   // available for this run
	PasswordStore string `json:"password_store"`
	// package quota, edited from "متقدم"
	PackageCapGB    float64 `json:"package_cap_gb"`
	LowQuotaPercent int     `json:"low_quota_percent"`
}

type routerView struct {
	Host              string `json:"host"`
	Port              int    `json:"port"`
	User              string `json:"user"`
	CAFile            string `json:"ca_file"`
	FingerprintSHA256 string `json:"fingerprint_sha256"`
	ServerName        string `json:"server_name"`
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	cfg := a.cfg
	info := a.info
	lastErr := a.lastErr
	a.mu.Unlock()
	st, _ := a.Store.Stats()
	writeJSON(w, stateResponse{
		Mode:            cfg.Mode,
		Info:            info,
		LastError:       lastErr,
		Packages:        a.Packages,
		Stats:           st,
		DataDir:         a.DataDir,
		Version:         Version,
		ErrorAction:     friendlyError(cfg.Router.Host, cfg.Mode, lastErr),
		Connected:       info != nil && cfg.Mode == "router",
		PasswordSaved:   cfg.PasswordEnc != "",
		PasswordSet:     cfg.PasswordEnc != "" || cfg.Router.Password != "",
		PasswordStore:   passwordStoreLabel(),
		PackageCapGB:    float64(cfg.PackageCapBytes) / (1000 * 1000 * 1000),
		LowQuotaPercent: cfg.LowQuotaPercent,
		Router: routerView{
			Host:              cfg.Router.Host,
			Port:              cfg.Router.Port,
			User:              cfg.Router.User,
			CAFile:            cfg.Router.CAFile,
			FingerprintSHA256: cfg.Router.FingerprintSHA256,
			ServerName:        cfg.Router.ServerName,
		},
	})
}

func (a *App) handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "طريقة غير مسموحة")
		return
	}
	var body struct {
		Mode              string `json:"mode"`
		Host              string `json:"host"`
		Port              int    `json:"port"`
		User              string `json:"user"`
		Password          string `json:"password"`
		CAFile            string `json:"ca_file"`
		FingerprintSHA256 string `json:"fingerprint_sha256"`
		ServerName        string `json:"server_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "طلب غير صالح")
		return
	}
	if body.Mode != "mock" && body.Mode != "router" {
		writeErr(w, 400, "الوضع لازم يكون mock أو router")
		return
	}
	a.mu.Lock()
	a.cfg.Mode = body.Mode
	if body.Host != "" {
		a.cfg.Router.Host = strings.TrimSpace(body.Host)
	}
	if body.Port != 0 {
		a.cfg.Router.Port = body.Port
	}
	if body.User != "" {
		a.cfg.Router.User = strings.TrimSpace(body.User)
	}
	storeErr := error(nil)
	if body.Password != "" {
		updated, err := config.SetPassword(a.cfg, body.Password)
		a.cfg = updated
		storeErr = err
	}
	a.cfg.Router.CAFile = strings.TrimSpace(body.CAFile)
	a.cfg.Router.FingerprintSHA256 = strings.TrimSpace(body.FingerprintSHA256)
	a.cfg.Router.ServerName = strings.TrimSpace(body.ServerName)
	cfg := a.cfg
	a.mu.Unlock()

	if err := config.Save(a.CfgPath, cfg); err != nil {
		writeErr(w, 500, "حفظ الإعدادات: "+err.Error())
		return
	}
	a.connect()
	a.Store.Log("connect", "محاولة اتصال ("+cfg.Mode+")")
	if storeErr != nil {
		// the password still works for this run, it just cannot be saved
		a.Store.Log("password", "الباسورد مش هيتخزن: "+storeErr.Error())
	}
	a.handleState(w, r)
}

// handleProbe reads the certificate the router presents on api-ssl without
// sending any credentials. Used to check an unfamiliar device (for example a
// clone board) before anything is trusted or written.
func (a *App) handleProbe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "طريقة غير مسموحة")
		return
	}
	var body struct {
		Host       string `json:"host"`
		Port       int    `json:"port"`
		ServerName string `json:"server_name"`
		TimeoutSec int    `json:"timeout_sec"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "طلب غير صالح")
		return
	}
	a.mu.Lock()
	cfg := a.cfg.Router
	a.mu.Unlock()
	if body.Host != "" {
		cfg.Host = strings.TrimSpace(body.Host)
	}
	if body.Port != 0 {
		cfg.Port = body.Port
	}
	if body.ServerName != "" {
		cfg.ServerName = strings.TrimSpace(body.ServerName)
	}
	if body.TimeoutSec >= 2 && body.TimeoutSec <= 20 {
		cfg.TimeoutSec = body.TimeoutSec
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(cfg.TimeoutSec+5)*time.Second)
	defer cancel()
	info, err := mikrotik.Probe(ctx, cfg)
	if err != nil {
		writeErr(w, 502, mikrotik.DescribeTLSFailure(err))
		return
	}
	writeJSON(w, info)
}

func (a *App) handleSessions(w http.ResponseWriter, r *http.Request) {
	rt, err := a.Router()
	if err != nil {
		writeErr(w, 503, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	s, err := rt.ActiveSessions(ctx)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	users, err := rt.ListUsers(ctx)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	writeJSON(w, map[string]any{"sessions": s, "users_on_router": len(users)})
}

func (a *App) handleBatches(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		bs, err := a.Store.Batches(50)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]any{"batches": bs})
	case http.MethodPost:
		a.createBatch(w, r)
	default:
		writeErr(w, 405, "طريقة غير مسموحة")
	}
}

func (a *App) handleBatchDetail(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimPrefix(r.URL.Path, "/api/batches/")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeErr(w, 400, "رقم دفعة غير صالح")
		return
	}
	b, err := a.Store.Batch(id)
	if err != nil {
		writeErr(w, 404, "الدفعة غير موجودة")
		return
	}
	cs, err := a.Store.CardsByBatch(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, map[string]any{"batch": b, "cards": cs})
}

func (a *App) handleCards(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	cs, err := a.Store.SearchCards(q, 200)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, map[string]any{"cards": cs})
}

func (a *App) handleCardAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/cards/")
	parts := strings.Split(rest, "/")
	code := parts[0]
	if code == "" {
		writeErr(w, 400, "كود غير صالح")
		return
	}
	c, err := a.Store.Card(code)
	if err != nil {
		writeErr(w, 404, "الكارت غير موجود في قاعدة البيانات")
		return
	}
	rt, err := a.Router()
	if err != nil {
		writeErr(w, 503, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	switch {
	case r.Method == http.MethodDelete:
		if err := rt.RemoveUser(ctx, c.Code); err != nil && !strings.Contains(err.Error(), "غير موجود") {
			writeErr(w, 502, err.Error())
			return
		}
		if err := a.Store.DeleteCard(c.Code); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		a.Store.Log("card_delete", "حذف الكارت "+c.Code)
	case r.Method == http.MethodPost && action == "extend":
		a.handleCardExtend(w, r, c.Code)
		return
	case r.Method == http.MethodPost && action == "customer":
		a.handleCardCustomer(w, r, c.Code)
		return
	case r.Method == http.MethodPost && action == "disable":
		if err := rt.SetUserDisabled(ctx, c.Code, true); err != nil {
			writeErr(w, 502, err.Error())
			return
		}
		a.Store.SetCardDisabled(c.Code, true)
		a.Store.Log("card_disable", "إيقاف الكارت "+c.Code)
	case r.Method == http.MethodPost && action == "enable":
		if err := rt.SetUserDisabled(ctx, c.Code, false); err != nil {
			writeErr(w, 502, err.Error())
			return
		}
		a.Store.SetCardDisabled(c.Code, false)
		a.Store.Log("card_enable", "تشغيل الكارت "+c.Code)
	default:
		writeErr(w, 405, "عملية غير معروفة")
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) handleEvents(w http.ResponseWriter, r *http.Request) {
	ev, err := a.Store.Events(100)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, map[string]any{"events": ev})
}

// handlePrint serves the PDF sheet for one batch.
func (a *App) handlePrint(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/print/")
	idStr := strings.TrimSuffix(rest, ".pdf")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeErr(w, 400, "رقم دفعة غير صالح")
		return
	}
	b, err := a.Store.Batch(id)
	if err != nil {
		writeErr(w, 404, "الدفعة غير موجودة")
		return
	}
	cs, err := a.Store.CardsByBatch(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	pkg, _ := a.Package(b.PackageID)
	sheet := pdfsheet.Sheet{BatchID: b.ID, Trial: b.IsTrial}
	for _, c := range cs {
		sheet.Cards = append(sheet.Cards, pdfsheet.Card{
			Serial:      c.Serial,
			Code:        c.Code,
			PackageName: pkg.Title,
			PriceEGP:    c.PriceEGP,
			Details:     a.Details(pkg),
		})
	}
	out, err := pdfsheet.Build(sheet)
	if err != nil {
		writeErr(w, 500, "توليد PDF: "+err.Error())
		return
	}
	a.Store.MarkBatchPrinted(b.ID)
	a.Store.Log("print", fmt.Sprintf("طبع الدفعة %d (%d كارت)", b.ID, len(cs)))
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"2a-cards-batch-%d.pdf\"", b.ID))
	w.Write(out)
}

// handleStatic serves the embedded web interface.
func (a *App) handleStatic(w http.ResponseWriter, r *http.Request) {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	if _, err := fs.Stat(sub, path); err != nil {
		path = "index.html"
	}
	http.ServeFileFS(w, r, sub, path)
}
