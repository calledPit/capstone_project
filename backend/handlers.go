package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

type API struct{ s *Store }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	return json.NewDecoder(r.Body).Decode(v)
}

func (api *API) routes() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })

	// Tanpa sesi: login dan ingest event (memakai API key aplikasi)
	m.HandleFunc("POST /api/auth/login", api.login)
	m.HandleFunc("POST /api/events/{appId}", api.ingestEvent)

	// Semua peran (Admin dan Analis)
	all, admin := api.auth, api.admin
	m.HandleFunc("POST /api/auth/logout", all(api.logout))
	m.HandleFunc("GET /api/auth/me", all(api.me))
	m.HandleFunc("GET /api/stream", all(api.stream))
	m.HandleFunc("GET /api/dashboard", all(api.dashboard))
	m.HandleFunc("GET /api/applications", all(api.listApps))
	m.HandleFunc("GET /api/applications/{id}", all(api.getApp))
	m.HandleFunc("GET /api/events", all(api.listEvents))
	m.HandleFunc("GET /api/alerts", all(api.listAlerts))
	m.HandleFunc("GET /api/alerts/{id}", all(api.getAlert))
	m.HandleFunc("PATCH /api/alerts/{id}", all(api.updateAlert))
	m.HandleFunc("GET /api/notifications", all(api.listNotifications))
	m.HandleFunc("POST /api/notifications/read-all", all(api.readAllNotifications))
	m.HandleFunc("POST /api/notifications/{alertId}/read", all(api.readNotification))
	m.HandleFunc("GET /api/reports/summary", all(api.reportSummary))
	m.HandleFunc("GET /api/reports/exports", all(api.listExports))
	m.HandleFunc("GET /api/reports/exports/{file}", all(api.downloadExport))
	m.HandleFunc("POST /api/reports/exports", all(api.createExport))
	m.HandleFunc("GET /api/model", all(api.modelStatus))
	m.HandleFunc("POST /api/model/evaluate", all(api.evaluateModel))

	// Khusus Admin
	m.HandleFunc("POST /api/applications", admin(api.createApp))
	m.HandleFunc("POST /api/applications/{id}/test", admin(api.testApp))
	m.HandleFunc("PATCH /api/applications/{id}", admin(api.updateApp))
	m.HandleFunc("POST /api/applications/{id}/rotate-key", admin(api.rotateKey))
	m.HandleFunc("DELETE /api/applications/{id}", admin(api.deleteApp))

	m.HandleFunc("GET /api/notification-config", admin(api.notificationConfig))
	m.HandleFunc("PATCH /api/notification-config/channels/{id}", admin(api.updateChannel))
	m.HandleFunc("POST /api/notification-config/channels/{id}/test", admin(api.testChannel))
	m.HandleFunc("POST /api/notification-config/recipients", admin(api.createRecipient))
	m.HandleFunc("PATCH /api/notification-config/recipients/{id}", admin(api.updateRecipient))
	m.HandleFunc("DELETE /api/notification-config/recipients/{id}", admin(api.deleteRecipient))
	m.HandleFunc("POST /api/notification-config/recipients/{id}/test", admin(api.testRecipient))

	m.HandleFunc("GET /api/users", admin(api.listUsers))
	m.HandleFunc("POST /api/users", admin(api.createUser))
	m.HandleFunc("PATCH /api/users/{id}", admin(api.updateUser))
	m.HandleFunc("DELETE /api/users/{id}", admin(api.deleteUser))
	m.HandleFunc("GET /api/audit", admin(api.listAudit))
	m.HandleFunc("PATCH /api/model/config", admin(api.updateModelConfig))
	m.HandleFunc("POST /api/model/test", admin(api.testModel))
	return m
}

// ---------- Dashboard ----------

// ---------- Applications ----------

func (api *API) listApps(w http.ResponseWriter, r *http.Request) {
	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	writeJSON(w, 200, api.s.apps)
}

func (api *API) getApp(w http.ResponseWriter, r *http.Request) {
	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	a := api.s.appByID(r.PathValue("id"))
	if a == nil {
		writeErr(w, 404, "Aplikasi tidak ditemukan.")
		return
	}
	writeJSON(w, 200, a)
}

var reSlug = regexp.MustCompile(`[^a-z0-9]+`)

func (api *API) createApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name, Desc, Method, DBHost, DBTable string
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		writeErr(w, 400, "Nama aplikasi wajib diisi.")
		return
	}
	if body.Method != "webhook" && body.Method != "worker" {
		writeErr(w, 400, "Metode integrasi harus webhook atau worker.")
		return
	}
	if body.Method == "worker" && strings.TrimSpace(body.DBHost) == "" {
		writeErr(w, 400, "Host database wajib diisi untuk worker audit log.")
		return
	}

	s := api.s
	s.mu.Lock()
	defer s.mu.Unlock()

	id := strings.Trim(reSlug.ReplaceAllString(strings.ToLower(body.Name), "-"), "-")
	if id == "" {
		id = "aplikasi"
	}
	base := id
	for i := 2; s.appByID(id) != nil; i++ {
		id = fmt.Sprintf("%s-%d", base, i)
	}
	if body.Desc == "" {
		body.Desc = "Aplikasi baru"
	}
	app := &Application{ID: id, Name: body.Name, Desc: body.Desc, Method: body.Method, Connected: false, LastEvent: "-",
		Endpoint: "/api/events/" + id, DBHost: body.DBHost, DBTable: body.DBTable, CreatedAt: formatDate(time.Now())}
	key := newAPIKey()
	app.setAPIKey(key)
	s.apps = append(s.apps, app)
	s.audit(currentUser(r), r, "Tambah aplikasi", app.Name+" ("+app.Method+")", "Berhasil")

	// API key hanya ditampilkan sekali, saat aplikasi dibuat
	writeJSON(w, 201, map[string]any{"application": app, "apiKey": key})
}

// testApp mensimulasikan "event pertama" agar status koneksi berubah menjadi Terhubung.
// Untuk webhook, event uji yang dikirim sungguhan lewat curl juga akan menandai aplikasi terhubung.
func (api *API) testApp(w http.ResponseWriter, r *http.Request) {
	s := api.s
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.appByID(r.PathValue("id"))
	if a == nil {
		writeErr(w, 404, "Aplikasi tidak ditemukan.")
		return
	}
	a.Connected = true
	a.LastEvent = time.Now().Format("15:04")
	a.EventsToday++
	s.audit(currentUser(r), r, "Uji koneksi aplikasi", a.Name, "Berhasil")
	writeJSON(w, 200, a)
}

// updateApp mengubah informasi aplikasi. Metode integrasi tidak bisa diubah
// (hapus lalu tambahkan ulang jika ingin ganti metode).
func (api *API) updateApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    *string `json:"name"`
		Desc    *string `json:"desc"`
		DBHost  *string `json:"dbHost"`
		DBTable *string `json:"dbTable"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	s := api.s
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.appByID(r.PathValue("id"))
	if a == nil {
		writeErr(w, 404, "Aplikasi tidak ditemukan.")
		return
	}
	if body.Name != nil {
		name := strings.TrimSpace(*body.Name)
		if name == "" {
			writeErr(w, 400, "Nama aplikasi wajib diisi.")
			return
		}
		if name != a.Name {
			for _, al := range s.alerts { // nama aplikasi di alert ikut diperbarui
				if al.AppID == a.ID {
					al.App = name
				}
			}
			a.Name = name
		}
	}
	if body.Desc != nil {
		a.Desc = strings.TrimSpace(*body.Desc)
	}
	if a.Method == "worker" {
		if body.DBHost != nil {
			if strings.TrimSpace(*body.DBHost) == "" {
				writeErr(w, 400, "Host database wajib diisi untuk worker audit log.")
				return
			}
			a.DBHost = strings.TrimSpace(*body.DBHost)
		}
		if body.DBTable != nil {
			a.DBTable = strings.TrimSpace(*body.DBTable)
		}
	}
	s.audit(currentUser(r), r, "Ubah aplikasi", a.Name, "Berhasil")
	writeJSON(w, 200, a)
}

// rotateKey membuat API key baru; key lama langsung tidak berlaku.
func (api *API) rotateKey(w http.ResponseWriter, r *http.Request) {
	s := api.s
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.appByID(r.PathValue("id"))
	if a == nil {
		writeErr(w, 404, "Aplikasi tidak ditemukan.")
		return
	}
	if a.Method != "webhook" {
		writeErr(w, 400, "API key hanya dipakai untuk metode Webhook / REST API.")
		return
	}
	key := newAPIKey()
	a.setAPIKey(key)
	s.audit(currentUser(r), r, "Buat ulang API key", a.Name, "Berhasil")
	writeJSON(w, 200, map[string]any{"application": a, "apiKey": key})
}

// deleteApp menghentikan pemantauan aplikasi. Riwayat alert tetap disimpan.
func (api *API) deleteApp(w http.ResponseWriter, r *http.Request) {
	s := api.s
	s.mu.Lock()
	defer s.mu.Unlock()
	id := r.PathValue("id")
	i := slices.IndexFunc(s.apps, func(a *Application) bool { return a.ID == id })
	if i < 0 {
		writeErr(w, 404, "Aplikasi tidak ditemukan.")
		return
	}
	s.audit(currentUser(r), r, "Hapus aplikasi", s.apps[i].Name, "Berhasil")
	s.apps = slices.Delete(s.apps, i, i+1)
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Alerts ----------

func (api *API) listAlerts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	app, typ, sev := q.Get("app"), q.Get("type"), q.Get("severity")
	kw := strings.ToLower(strings.TrimSpace(q.Get("q")))

	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	out := []*Alert{}
	for _, a := range api.s.sortedAlerts() {
		if app != "" && a.App != app || typ != "" && a.Type != typ || sev != "" && a.Severity != sev {
			continue
		}
		if kw != "" && !slices.ContainsFunc([]string{a.App, a.Type, a.IP, a.Endpoint}, func(f string) bool {
			return strings.Contains(strings.ToLower(f), kw)
		}) {
			continue
		}
		out = append(out, a)
	}
	writeJSON(w, 200, map[string]any{"items": out, "total": len(api.s.alerts)})
}

func (api *API) getAlert(w http.ResponseWriter, r *http.Request) {
	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	a := api.s.alertByID(r.PathValue("id"))
	if a == nil {
		writeErr(w, 404, "Alert tidak ditemukan.")
		return
	}
	resp := map[string]any{"alert": a}
	if app := api.s.appByID(a.AppID); app != nil {
		resp["method"] = app.Method
	}
	writeJSON(w, 200, resp)
}

func (api *API) updateAlert(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Status  *string `json:"status"`
		Note    *string `json:"note"`
		Checked []bool  `json:"checked"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	s := api.s
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.alertByID(r.PathValue("id"))
	if a == nil {
		writeErr(w, 404, "Alert tidak ditemukan.")
		return
	}
	if body.Status != nil {
		if !slices.Contains([]string{"Baru", "Ditangani", "Diabaikan"}, *body.Status) {
			writeErr(w, 400, "Status tidak valid.")
			return
		}
		if a.Status != *body.Status {
			s.audit(currentUser(r), r, "Ubah status alert", fmt.Sprintf("%s: %s → %s", a.ID, a.Status, *body.Status), "Berhasil")
		}
		a.Status = *body.Status
		if a.Status == "Ditangani" {
			for i := range a.Checked {
				a.Checked[i] = true
			}
		}
	}
	if body.Note != nil {
		a.Note = strings.TrimSpace(*body.Note)
	}
	if body.Checked != nil && len(body.Checked) == len(a.Checked) && a.Status != "Ditangani" {
		copy(a.Checked, body.Checked)
	}
	writeJSON(w, 200, a)
}

// ---------- Notifications ----------

func (api *API) listNotifications(w http.ResponseWriter, r *http.Request) {
	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	out := make([]Notification, 0, len(api.s.notifications))
	for _, n := range api.s.notifications {
		c := *n
		c.Ago = agoText(n.CreatedAt)
		out = append(out, c)
	}
	writeJSON(w, 200, out)
}

func (api *API) readAllNotifications(w http.ResponseWriter, r *http.Request) {
	api.s.mu.Lock()
	for _, n := range api.s.notifications {
		n.Read = true
	}
	api.s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) readNotification(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("alertId")
	api.s.mu.Lock()
	for _, n := range api.s.notifications {
		if n.AlertID == id {
			n.Read = true
		}
	}
	api.s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Reports ----------

func (api *API) reportSummary(w http.ResponseWriter, r *http.Request) {
	api.s.mu.RLock()
	rep := api.s.buildReport(r.URL.Query().Get("period"), r.URL.Query().Get("app"))
	api.s.mu.RUnlock()
	writeJSON(w, 200, rep)
}

// buildReport menyusun ringkasan laporan untuk periode dan aplikasi tertentu. Pemanggil memegang s.mu.
func (s *Store) buildReport(period, app string) ReportSummary {
	rep := s.report
	if period != "" {
		rep.Period = period
	}
	if app != "" {
		rep.App = app
		if app != "Semua aplikasi" { // hanya endpoint milik aplikasi yang dipilih
			rep.TopEndpoints = slices.DeleteFunc(slices.Clone(rep.TopEndpoints), func(e EndpointSummary) bool { return e.App != app })
		}
	}
	rep.Recommendations = buildRecommendations(rep.TopEndpoints)
	rep.MainIssues = buildMainIssues(rep.TopEndpoints)
	return rep
}

func (api *API) listExports(w http.ResponseWriter, r *http.Request) {
	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	writeJSON(w, 200, api.s.exports)
}

func (api *API) createExport(w http.ResponseWriter, r *http.Request) {
	var body struct{ Kind, Period, App, Format string }
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	if body.Kind != "Umum" && body.Kind != "Rinci" {
		writeErr(w, 400, "Jenis laporan harus Umum atau Rinci.")
		return
	}
	ext := "pdf"
	if strings.EqualFold(body.Format, "CSV") {
		ext = "csv"
	}
	now := time.Now()
	e := ExportEntry{
		File: fmt.Sprintf("laporan-%s-%s.%s", strings.ToLower(body.Kind), now.Format("20060102-150405"), ext),
		Kind: body.Kind, Period: body.Period, App: body.App, Format: strings.ToUpper(ext), Created: formatDate(now),
	}
	api.s.mu.Lock()
	api.s.exports = append([]ExportEntry{e}, api.s.exports...)
	api.s.audit(currentUser(r), r, "Ekspor laporan", e.File, "Berhasil")
	api.s.mu.Unlock()
	writeJSON(w, 201, e)
}

// ---------- Event ingest (webhook) ----------

func (api *API) ingestEvent(w http.ResponseWriter, r *http.Request) {
	appID := r.PathValue("appId")
	if ok, retry := ingestLimit.allow(appID); !ok {
		tooMany(w, retry, "Batas pengiriman event terlampaui.")
		return
	}
	var raw IncomingEvent
	if err := readJSON(r, &raw); err != nil {
		writeErr(w, 400, "Body harus JSON, contoh: {\"event\":\"request\",\"ip\":\"203.0.113.14\",\"path\":\"/login\",\"payload\":\"...\"}")
		return
	}
	ev := normalizeEvent(raw)
	key := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))

	// Tahap 1 (dengan kunci): validasi API key, hitung traffic, jalankan aturan berbasis waktu.
	s := api.s
	s.mu.Lock()
	app := s.appByID(appID)
	if app == nil {
		s.mu.Unlock()
		writeErr(w, 404, "Aplikasi tidak ditemukan.")
		return
	}
	if !keyMatches(app.APIKeyHash, key) {
		s.mu.Unlock()
		writeErr(w, 401, "API key tidak valid.")
		return
	}
	now := time.Now()
	app.Connected = true
	app.LastEvent = now.Format("15:04")
	app.EventsToday++
	s.traffic[len(s.traffic)-1]++
	rules := s.det.classify(ev)
	cfg := s.llm
	s.dirty = true
	s.mu.Unlock()

	// Tahap 2 (tanpa kunci): klasifikasi LLM lokal bila aktif, aturan cadangan bila tidak.
	c, llmErr := hybridClassify(r.Context(), cfg, ev, rules)
	if llmErr != nil {
		log.Printf("LLM gagal, memakai aturan cadangan: %v", llmErr)
	}

	// Tahap 3 (dengan kunci): simpan event dan buat alert.
	s.mu.Lock()
	defer s.mu.Unlock()
	if app = s.appByID(appID); app == nil {
		writeErr(w, 404, "Aplikasi tidak ditemukan.")
		return
	}
	if c == nil {
		s.recordEvent(app, ev, nil, "", now)
		writeJSON(w, 202, map[string]any{"accepted": true, "alert": nil})
		return
	}

	s.anomaly[len(s.anomaly)-1]++
	s.alertSeq++
	method := ev.Method
	if method == "" {
		method = "POST"
	}
	ipText := ev.IP
	if ipText == "" {
		ipText = "IP tidak diketahui"
	}
	logs := []LogLine{{T: now.Format("15:04:05"), Text: fmt.Sprintf("%s %s  from %s", method, ev.Path, ipText)}}
	if ev.Payload != "" {
		logs = append(logs, LogLine{Text: "payload: " + shortPayload(ev.Payload), Danger: true})
	}
	if ev.Response != 0 {
		logs = append(logs, LogLine{T: now.Format("15:04:05"), Text: fmt.Sprintf("response %d", ev.Response), Muted: true})
	}
	guide := guideFor(c.Type, ipText, ev.Path)
	a := &Alert{
		ID: fmt.Sprintf("ALR-%d", s.alertSeq), Time: now.Format("15:04"), Date: formatDate(now), App: app.Name, AppID: app.ID,
		Type: c.Type, IP: ipText, Severity: c.Severity, Status: "Baru", Endpoint: ev.Path, Requests: "1 event",
		Confidence: c.Confidence, RiskScore: c.RiskScore, Engine: c.Engine, Reason: c.Reason, Log: logs, Guide: guide,
		Checked: make([]bool, len(guide)), CreatedAt: now,
	}
	if c.Requests != "" {
		a.Requests = c.Requests
	}
	s.alerts = append(s.alerts, a)
	s.recordEvent(app, ev, c, a.ID, now)
	s.classBase[dashboardClass(c.Type)]++
	if c.Severity == "Tinggi" {
		s.high24h++
	}
	s.dispatch(a) // teruskan ke Telegram / email sesuai Konfigurasi Notifikasi
	s.notifications = append([]*Notification{{
		AlertID: a.ID, Title: fmt.Sprintf("Alert %s: %s", c.Severity, c.Type), App: app.Name, Severity: c.Severity, CreatedAt: now,
	}}, s.notifications...)
	alertHub.publish("alert", map[string]any{"alertId": a.ID, "severity": a.Severity, "type": a.Type, "app": a.App})

	writeJSON(w, 201, map[string]any{"accepted": true, "alert": a})
}
