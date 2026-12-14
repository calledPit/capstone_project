package main

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// BE-03: API ingest log (POST /api/events/{appId}), BE-04: normalisasi dan penyimpanan log.
//
// Setiap event dari aplikasi dinormalisasi ke format yang sama sebelum diklasifikasi:
// method huruf besar, path selalu diawali "/", query string dipisah ke payload, IP divalidasi,
// nama event huruf kecil, dan payload dipotong. Event disimpan di log (maksimal 5.000 terakhir)
// beserta hasil klasifikasinya.

const eventsMax = 5000

type EventRecord struct {
	ID       int    `json:"id"`
	Time     string `json:"time"` // "19 Nov 2026 10:42:11"
	AppID    string `json:"appId"`
	App      string `json:"app"`
	Event    string `json:"event"`
	IP       string `json:"ip"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Payload  string `json:"payload"`
	User     string `json:"user"`
	Response int    `json:"response"`
	Label    string `json:"label"`   // jenis serangan atau "Normal"
	AlertID  string `json:"alertId"` // kosong jika tidak menjadi alert
	Engine   string `json:"engine"`
}

func normalizeEvent(ev IncomingEvent) IncomingEvent {
	ev.Event = strings.ToLower(strings.TrimSpace(ev.Event))
	if ev.Event == "" {
		ev.Event = "request"
	}
	ev.Method = strings.ToUpper(strings.TrimSpace(ev.Method))
	ev.Path = strings.TrimSpace(ev.Path)
	if i := strings.IndexByte(ev.Path, '?'); i >= 0 { // pisahkan query string ke payload
		q := ev.Path[i+1:]
		ev.Path = ev.Path[:i]
		if ev.Payload == "" {
			ev.Payload = q
		} else {
			ev.Payload = q + "&" + ev.Payload
		}
	}
	if ev.Path == "" {
		ev.Path = "/"
	} else if !strings.HasPrefix(ev.Path, "/") {
		ev.Path = "/" + ev.Path
	}
	// Payload ter-encode URL (%27, %3C) didekode agar pola serangan tetap terlihat
	if dec, err := url.QueryUnescape(ev.Payload); err == nil {
		ev.Payload = dec
	}
	ev.Payload = strings.TrimSpace(ev.Payload)
	if len(ev.Payload) > 2000 {
		ev.Payload = ev.Payload[:2000]
	}
	ip := strings.TrimSpace(ev.IP)
	if net.ParseIP(ip) == nil {
		ip = ""
	}
	ev.IP = ip
	ev.User = strings.TrimSpace(ev.User)
	if ev.Response < 0 || ev.Response > 599 {
		ev.Response = 0
	}
	return ev
}

// recordEvent menyimpan event ke log. Dipanggil dengan s.mu terkunci.
func (s *Store) recordEvent(app *Application, ev IncomingEvent, c *Classification, alertID string, now time.Time) {
	s.eventSeq++
	rec := EventRecord{ID: s.eventSeq, Time: formatDate(now) + " " + now.Format("15:04:05"), AppID: app.ID, App: app.Name,
		Event: ev.Event, IP: ev.IP, Method: ev.Method, Path: ev.Path, Payload: shortPayload(ev.Payload), User: ev.User,
		Response: ev.Response, Label: "Normal", AlertID: alertID}
	if c != nil {
		rec.Label, rec.Engine = c.Type, c.Engine
	}
	s.events = append(s.events, rec)
	if len(s.events) > eventsMax {
		s.events = s.events[len(s.events)-eventsMax:]
	}
}

// GET /api/events?app=hris&limit=50: log event terbaru (paling baru di atas).
func (api *API) listEvents(w http.ResponseWriter, r *http.Request) {
	app := r.URL.Query().Get("app")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	out := []EventRecord{}
	total := 0
	for i := len(api.s.events) - 1; i >= 0; i-- {
		e := api.s.events[i]
		if app != "" && e.AppID != app {
			continue
		}
		total++
		if len(out) < limit {
			out = append(out, e)
		}
	}
	writeJSON(w, 200, map[string]any{"items": out, "total": total})
}
