package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// LLM-02: deteksi serangan dengan model LLM lokal.
// LLM-03: tingkat risiko (skor 0-100) dan penjelasan dari LLM.
//
// Model dijalankan lokal lewat Ollama (https://ollama.com), sehingga log tidak keluar dari
// jaringan perusahaan. Contoh: `ollama pull qwen2.5:3b` lalu aktifkan di halaman Model AI
// dengan URL http://127.0.0.1:11434. Konfigurasi awal juga bisa lewat env
// SIBERSENTRI_LLM_URL dan SIBERSENTRI_LLM_MODEL.
//
// Bila LLM tidak aktif, tidak terjangkau, atau jawabannya tidak valid, klasifikasi memakai
// aturan cadangan (classify.go). Serangan berbasis pola waktu (Brute Force, Credential
// Stuffing, Request Flooding) selalu dideteksi aturan karena LLM hanya melihat satu event.

const engineRules = "Aturan cadangan"

type LLMConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	Model   string `json:"model"`
}

var llmClient = &http.Client{Timeout: 20 * time.Second}

// Jenis yang hanya bisa dikenali dari rangkaian event, bukan satu event.
var statefulTypes = []string{"Brute Force", "Credential Stuffing", "Request Flooding"}

func riskScore(sev, conf string) int {
	base := map[string]int{"Kritis": 90, "Tinggi": 72, "Sedang": 48, "Rendah": 22}[sev]
	switch conf {
	case "Tinggi":
		base += 6
	case "Rendah":
		base -= 8
	}
	return max(1, min(100, base))
}

func severityFromScore(score int) string {
	switch {
	case score >= 85:
		return "Kritis"
	case score >= 65:
		return "Tinggi"
	case score >= 40:
		return "Sedang"
	}
	return "Rendah"
}

const llmSystemPrompt = `Anda adalah analis keamanan aplikasi web. Klasifikasikan SATU event log HTTP.
Jenis yang diizinkan: SQL Injection, XSS, Command Injection, Path Traversal, Akses Tidak Sah, Normal.
Pedoman:
- SQL Injection: perintah atau tautologi SQL di parameter (UNION SELECT, ' OR 1=1, SLEEP(), komentar --).
- XSS: tag <script>, atribut event HTML (onerror=), javascript: di input.
- Command Injection: pemisah shell (; | && $() backtick) diikuti perintah OS.
- Path Traversal: ../ atau path file sistem (/etc/passwd, win.ini), termasuk bentuk ter-encode.
- Akses Tidak Sah: membuka file sensitif (.env, .git, backup) atau halaman admin yang ditolak (401/403).
- Normal: lalu lintas biasa, termasuk teks wajar yang kebetulan memuat kata seperti "select" atau tanda petik pada nama.
risk_score 0-100: dampak jika berhasil x keyakinan. Naikkan bila response 2xx (serangan mungkin berhasil).
explanation: 1-2 kalimat bahasa Indonesia untuk IT support non-spesialis, sebut bagian input yang mencurigakan.
Jawab hanya JSON sesuai skema.`

var llmSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"type":        map[string]any{"type": "string", "enum": []string{"SQL Injection", "XSS", "Command Injection", "Path Traversal", "Akses Tidak Sah", "Normal"}},
		"confidence":  map[string]any{"type": "string", "enum": []string{"Tinggi", "Sedang", "Rendah"}},
		"risk_score":  map[string]any{"type": "integer", "minimum": 0, "maximum": 100},
		"explanation": map[string]any{"type": "string"},
	},
	"required": []string{"type", "confidence", "risk_score", "explanation"},
}

type llmVerdict struct {
	Type        string `json:"type"`
	Confidence  string `json:"confidence"`
	RiskScore   int    `json:"risk_score"`
	Explanation string `json:"explanation"`
}

// llmClassify meminta model mengklasifikasikan satu event. nil + nil = event normal.
func llmClassify(ctx context.Context, cfg LLMConfig, ev IncomingEvent) (*Classification, error) {
	evJSON, _ := json.Marshal(map[string]any{"event": ev.Event, "method": ev.Method, "path": ev.Path,
		"payload": shortPayload(ev.Payload), "user": ev.User, "response": ev.Response})
	reqBody, _ := json.Marshal(map[string]any{
		"model":    cfg.Model,
		"stream":   false,
		"format":   llmSchema,
		"options":  map[string]any{"temperature": 0},
		"messages": []map[string]string{{"role": "system", "content": llmSystemPrompt}, {"role": "user", "content": string(evJSON)}},
	})
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(cfg.URL, "/")+"/api/chat", bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := llmClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("server LLM tidak dapat dihubungi (%s)", cfg.URL)
	}
	defer res.Body.Close()
	var out struct {
		Message struct{ Content string } `json:"message"`
		Error   string                   `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, errors.New("jawaban server LLM tidak valid")
	}
	if res.StatusCode != 200 {
		if out.Error != "" {
			return nil, fmt.Errorf("server LLM: %s", out.Error)
		}
		return nil, fmt.Errorf("server LLM mengembalikan status %d", res.StatusCode)
	}
	var v llmVerdict
	if err := json.Unmarshal([]byte(out.Message.Content), &v); err != nil {
		return nil, errors.New("model tidak menjawab dalam format JSON")
	}
	if v.Type == "Normal" {
		return nil, nil
	}
	if !slices.Contains(threatTypes, v.Type) || strings.TrimSpace(v.Explanation) == "" {
		return nil, errors.New("jenis serangan dari model tidak dikenal")
	}
	if !slices.Contains([]string{"Tinggi", "Sedang", "Rendah"}, v.Confidence) {
		v.Confidence = "Sedang"
	}
	score := max(1, min(100, v.RiskScore))
	return &Classification{Type: v.Type, Severity: severityFromScore(score), Confidence: v.Confidence,
		RiskScore: score, Reason: strings.TrimSpace(v.Explanation), Engine: "LLM (" + cfg.Model + ")"}, nil
}

// detector menyimpan state aturan berbasis waktu. Store memakai detector miliknya;
// evaluasi model memakai detector terpisah agar tidak mengganggu data asli.
type detector struct {
	failedLogins map[string][]failedLogin
	requestLog   map[string][]time.Time
}

func newDetector() *detector {
	return &detector{failedLogins: map[string][]failedLogin{}, requestLog: map[string][]time.Time{}}
}

// hybridClassify menggabungkan aturan dan LLM. rules = hasil aturan (sudah dihitung dengan state).
// Dipanggil TANPA kunci Store karena pemanggilan LLM bisa memakan beberapa detik.
func hybridClassify(ctx context.Context, cfg LLMConfig, ev IncomingEvent, rules *Classification) (*Classification, error) {
	finish := func(c *Classification, engine string) *Classification {
		if c == nil {
			return nil
		}
		if c.Engine == "" {
			c.Engine = engine
		}
		if c.RiskScore == 0 {
			c.RiskScore = riskScore(c.Severity, c.Confidence)
		}
		return c
	}
	if rules != nil && slices.Contains(statefulTypes, rules.Type) {
		return finish(rules, engineRules), nil
	}
	if !cfg.Enabled || cfg.URL == "" || cfg.Model == "" || (ev.Path == "" && ev.Payload == "") {
		return finish(rules, engineRules), nil
	}
	c, err := llmClassify(ctx, cfg, ev)
	if err != nil {
		return finish(rules, engineRules), err // LLM gagal: aturan cadangan
	}
	if c == nil && rules != nil {
		// LLM menilai normal tetapi aturan menemukan pola serangan: tetap laporkan agar tidak terlewat.
		return finish(rules, engineRules), nil
	}
	return c, nil
}
