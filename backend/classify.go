package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Klasifikasi berbasis aturan (regex + pola waktu). Dipakai sebagai aturan cadangan bila LLM
// lokal tidak aktif atau gagal (llm.go), dan selalu dipakai untuk serangan berbasis rangkaian
// event (Brute Force, Credential Stuffing, Request Flooding).

type IncomingEvent struct {
	Event    string `json:"event"` // contoh: "request", "login_failed", "access_denied"
	IP       string `json:"ip"`
	Method   string `json:"method"`  // GET/POST
	Path     string `json:"path"`    // endpoint aplikasi yang diakses
	Payload  string `json:"payload"` // query string / body
	User     string `json:"user"`
	Response int    `json:"response"` // status code dari aplikasi
}

type Classification struct {
	Type       string
	Severity   string
	Confidence string
	Reason     string
	Requests   string // ringkasan jumlah request, kosong = "1 event"
	RiskScore  int    // 0-100 (LLM-03)
	Engine     string // mesin yang menghasilkan klasifikasi
}

var (
	reSQLiStrong = regexp.MustCompile(`(?i)(union\s+select|;\s*drop\s+table|sleep\s*\(|benchmark\s*\(|information_schema)`)
	reSQLiWeak   = regexp.MustCompile(`(?i)('\s*or\s*'?\d*'?\s*=\s*'?\d*|'\s*or\s+1\s*=\s*1|--\s*$|'\s*--)`)
	reXSS        = regexp.MustCompile(`(?i)(<\s*script|javascript:|on(error|load|mouseover)\s*=|<\s*iframe)`)
	reCmdInj     = regexp.MustCompile("(?i)(;|\\||&&|\\$\\(|`)\\s*(cat|ls|id|whoami|uname|wget|curl|nc|bash|sh|ping|rm|powershell)\\b")
	reTraversal  = regexp.MustCompile(`(?i)(\.\./|\.\.\\|%2e%2e(%2f|/|%5c)|\.\.%2f|/etc/passwd|win\.ini|boot\.ini)`)
	reSensitive  = regexp.MustCompile(`(?i)(/\.env|/\.git|/config\.php|/backup\S*\.(sql|zip)|/phpmyadmin)`)
	reAdminPath  = regexp.MustCompile(`(?i)(/admin|/wp-admin|/actuator|/server-status|/manage)`)
)

// Jenis ancaman yang dikenali. Dashboard tetap memakai 4 kelompok (lihat dashboardClass).
var threatTypes = []string{
	"SQL Injection", "XSS", "Brute Force", "Credential Stuffing", "Path Traversal",
	"Command Injection", "Request Flooding", "Akses Tidak Sah", "Lainnya",
}

func dashboardClass(typ string) string {
	switch typ {
	case "SQL Injection", "XSS", "Brute Force":
		return typ
	}
	return "Lainnya"
}

const (
	loginThreshold   = 5
	loginWindow      = 5 * time.Minute
	stuffingMinUsers = 3 // >= 3 akun berbeda dari satu IP = credential stuffing
	floodThreshold   = 20
	floodWindow      = 10 * time.Second
)

type failedLogin struct {
	at   time.Time
	user string
}

func pruneTimes(list []time.Time, now time.Time, win time.Duration) []time.Time {
	kept := list[:0]
	for _, t := range list {
		if now.Sub(t) < win {
			kept = append(kept, t)
		}
	}
	return kept
}

func sevIfSuccess(resp int, ok, otherwise string) string {
	if resp >= 200 && resp < 300 {
		return ok
	}
	return otherwise
}

// classify mengembalikan nil jika event dianggap normal.
// Tidak aman dipakai bersamaan: pemanggil menjaga akses (Store memanggilnya dengan s.mu terkunci).
func (s *detector) classify(ev IncomingEvent) *Classification {
	now := time.Now()
	text := ev.Path + " " + ev.Payload

	// Hitung semua request per IP untuk deteksi flooding.
	flooded := false
	if ev.IP != "" {
		reqs := append(pruneTimes(s.requestLog[ev.IP], now, floodWindow), now)
		s.requestLog[ev.IP] = reqs
		flooded = len(reqs) == floodThreshold // alert sekali saat ambang tercapai
	}

	switch {
	case reSQLiStrong.MatchString(text):
		return &Classification{Type: "SQL Injection", Severity: sevIfSuccess(ev.Response, "Kritis", "Tinggi"), Confidence: "Tinggi",
			Reason: "Input memuat perintah SQL (UNION/SLEEP/DROP) yang tidak pernah dipakai aplikasi secara normal."}
	case reCmdInj.MatchString(text):
		return &Classification{Type: "Command Injection", Severity: sevIfSuccess(ev.Response, "Kritis", "Tinggi"), Confidence: "Tinggi",
			Reason: "Input memuat pemisah perintah shell (; | && $()) diikuti perintah sistem operasi."}
	case reTraversal.MatchString(text):
		return &Classification{Type: "Path Traversal", Severity: sevIfSuccess(ev.Response, "Kritis", "Tinggi"), Confidence: "Tinggi",
			Reason: "Path atau parameter berisi ../ atau nama file sistem untuk keluar dari direktori yang diizinkan."}
	case reSQLiWeak.MatchString(text):
		return &Classification{Type: "SQL Injection", Severity: sevIfSuccess(ev.Response, "Kritis", "Sedang"), Confidence: "Sedang",
			Reason: "Parameter memuat pola tautologi SQL (OR '1'='1') atau komentar SQL yang lazim dipakai untuk melewati filter."}
	case reXSS.MatchString(text):
		return &Classification{Type: "XSS", Severity: "Sedang", Confidence: "Tinggi",
			Reason: "Input berisi tag script atau atribut event HTML yang dapat menjalankan JavaScript di browser pengguna."}
	case reSensitive.MatchString(ev.Path):
		return &Classification{Type: "Akses Tidak Sah", Severity: sevIfSuccess(ev.Response, "Kritis", "Sedang"), Confidence: "Tinggi",
			Reason: "Permintaan ke file sensitif (konfigurasi, repositori, atau backup) yang tidak seharusnya dapat diakses publik."}
	case ev.Event == "access_denied" || (ev.Event != "login_failed" && (ev.Response == 401 || ev.Response == 403) && reAdminPath.MatchString(ev.Path)):
		return &Classification{Type: "Akses Tidak Sah", Severity: "Sedang", Confidence: "Sedang",
			Reason: "Percobaan membuka halaman atau API yang membutuhkan hak akses lebih tinggi dan ditolak aplikasi."}
	}

	if ev.Event == "login_failed" && ev.IP != "" {
		kept := s.failedLogins[ev.IP][:0]
		for _, f := range s.failedLogins[ev.IP] {
			if now.Sub(f.at) < loginWindow {
				kept = append(kept, f)
			}
		}
		kept = append(kept, failedLogin{now, ev.User})
		s.failedLogins[ev.IP] = kept
		if len(kept) == loginThreshold { // alert sekali saat ambang tercapai
			users := map[string]bool{}
			for _, f := range kept {
				users[f.user] = true
			}
			req := fmt.Sprintf("%d dalam %d menit", len(kept), int(loginWindow.Minutes()))
			if len(users) >= stuffingMinUsers {
				return &Classification{Type: "Credential Stuffing", Severity: "Tinggi", Confidence: "Tinggi", Requests: req,
					Reason: fmt.Sprintf("%d login gagal ke %d akun berbeda dari IP yang sama, pola khas penggunaan daftar kredensial bocor.", len(kept), len(users))}
			}
			return &Classification{Type: "Brute Force", Severity: "Tinggi", Confidence: "Tinggi", Requests: req,
				Reason: fmt.Sprintf("%d percobaan login gagal dari IP yang sama dalam %d menit.", len(kept), int(loginWindow.Minutes()))}
		}
	}

	if flooded {
		return &Classification{Type: "Request Flooding", Severity: "Tinggi", Confidence: "Sedang",
			Requests: fmt.Sprintf("%d dalam %d detik", floodThreshold, int(floodWindow.Seconds())),
			Reason:   "Jumlah request dari satu IP jauh di atas pola normal dalam waktu sangat singkat (indikasi DoS)."}
	}
	return nil
}

func guideFor(typ, ip, endpoint string) []GuideStep {
	block := GuideStep{"Blokir IP sumber", fmt.Sprintf("Tambahkan %s ke daftar blokir firewall.", ip)}
	switch typ {
	case "SQL Injection":
		return []GuideStep{block,
			{"Tinjau parameter yang diserang", fmt.Sprintf("Periksa input pada endpoint %s.", endpoint)},
			{"Periksa log akses 24 jam terakhir", "Pastikan tidak ada akses data yang tidak wajar."},
			{"Perbarui validasi input", "Gunakan query terparameter pada aplikasi."}}
	case "XSS":
		return []GuideStep{block,
			{"Periksa konten yang tersimpan", "Hapus skrip berbahaya yang mungkin tersimpan di database."},
			{"Terapkan output encoding", fmt.Sprintf("Escape output pada halaman yang memakai %s.", endpoint)},
			{"Aktifkan Content-Security-Policy", "Batasi sumber skrip yang boleh dijalankan browser."}}
	case "Credential Stuffing":
		return []GuideStep{block,
			{"Paksa reset password akun yang ditarget", "Akun dengan login berhasil dari IP tersebut harus segera diganti password-nya."},
			{"Aktifkan CAPTCHA dan rate limiting", fmt.Sprintf("Batasi percobaan login per IP pada %s.", endpoint)},
			{"Wajibkan MFA", "Verifikasi dua langkah mencegah login walau password bocor."}}
	case "Path Traversal":
		return []GuideStep{block,
			{"Periksa file yang terbaca", fmt.Sprintf("Cek respons %s, pastikan tidak ada file sistem yang terkirim.", endpoint)},
			{"Validasi nama file", "Gunakan daftar file yang diizinkan, tolak ../ dan path absolut."},
			{"Batasi hak akses proses", "Jalankan aplikasi dengan user yang hanya bisa membaca folder miliknya."}}
	case "Command Injection":
		return []GuideStep{block,
			{"Isolasi server", "Periksa proses dan koneksi keluar yang tidak dikenal; putuskan jika perlu."},
			{"Nonaktifkan fitur terdampak", fmt.Sprintf("Matikan sementara endpoint %s sampai diperbaiki.", endpoint)},
			{"Hindari eksekusi shell", "Ganti pemanggilan shell dengan library, atau gunakan argumen terpisah tanpa shell."}}
	case "Request Flooding":
		return []GuideStep{block,
			{"Aktifkan rate limiting", fmt.Sprintf("Batasi jumlah request per IP pada %s.", endpoint)},
			{"Pantau ketersediaan layanan", "Pastikan aplikasi tetap dapat diakses pengguna normal."},
			{"Gunakan proteksi DDoS", "Aktifkan perlindungan di CDN atau firewall bila serangan berlanjut."}}
	case "Akses Tidak Sah":
		return []GuideStep{block,
			{"Tinjau hak akses endpoint", fmt.Sprintf("Pastikan %s hanya bisa dibuka peran yang berwenang.", endpoint)},
			{"Sembunyikan file sensitif", "Pindahkan .env, .git, dan file backup ke luar folder publik."},
			{"Periksa akun yang dipakai", "Jika memakai akun valid, ganti password dan tinjau perannya."}}
	default: // Brute Force
		return []GuideStep{block,
			{"Aktifkan rate limiting login", fmt.Sprintf("Batasi percobaan login pada %s.", endpoint)},
			{"Reset password akun yang ditarget", "Minta pengguna terkait mengganti password."},
			{"Pertimbangkan MFA", "Tambahkan verifikasi dua langkah untuk akun penting."}}
	}
}

func shortPayload(p string) string {
	p = strings.TrimSpace(p)
	if len(p) > 160 {
		return p[:160] + "…"
	}
	return p
}
