package main

import (
	"cmp"
	"slices"
	"strings"
)

// Rekomendasi issue pada laporan (Saran 3, usability testing P2).
// Satu issue = satu endpoint yang diserang. Di produk, teks rekomendasi disusun oleh model AI lokal;
// pada mockup ini memakai templat per jenis serangan.

type Recommendation struct {
	Priority string   `json:"priority"` // Segera | Tinggi | Sedang | Rendah
	Issue    string   `json:"issue"`    // mis. "SQL Injection pada HRIS"
	Types    []string `json:"types"`
	App      string   `json:"app"`
	Endpoint string   `json:"endpoint"`
	Count    int      `json:"count"`   // frekuensi kejadian pada periode laporan
	Highest  string   `json:"highest"` // tingkat bahaya tertinggi
	Action   string   `json:"action"`  // saran tindakan ringkas (laporan umum)
	Steps    []string `json:"steps"`   // langkah rinci (laporan rinci)
}

type recTemplate struct {
	action string
	steps  []string
}

var recTemplates = map[string]recTemplate{
	"SQL Injection": {"Gunakan query terparameter dan validasi input pada endpoint yang diserang.", []string{
		"Ganti query yang disusun dari string dengan prepared statement.",
		"Validasi tipe dan batasi panjang setiap parameter input.",
		"Batasi hak akun database aplikasi hanya pada tabel yang diperlukan.",
		"Tambahkan aturan WAF untuk pola SQL Injection.",
	}},
	"XSS": {"Terapkan output encoding dan sanitasi input HTML.", []string{
		"Encode data pengguna sesuai konteks (HTML, atribut, JavaScript) sebelum ditampilkan.",
		"Sanitasi input yang mengizinkan teks kaya (rich text).",
		"Terapkan header Content-Security-Policy.",
		"Set cookie sesi dengan atribut HttpOnly dan Secure.",
	}},
	"Brute Force": {"Aktifkan rate limiting login dan penguncian akun sementara.", []string{
		"Batasi jumlah percobaan login per IP dan per akun.",
		"Kunci akun sementara setelah beberapa kali gagal.",
		"Tambahkan CAPTCHA setelah percobaan gagal berulang.",
		"Wajibkan MFA untuk akun admin.",
	}},
	"Credential Stuffing": {"Wajibkan MFA dan paksa ganti password akun yang menjadi sasaran.", []string{
		"Aktifkan MFA untuk seluruh pengguna.",
		"Deteksi satu IP yang mencoba login ke banyak akun berbeda.",
		"Minta pengguna terdampak mengganti password.",
		"Tolak password yang ada di daftar kebocoran publik.",
	}},
	"Path Traversal": {"Batasi akses file hanya pada direktori yang diizinkan.", []string{
		"Gunakan ID file, bukan nama atau path dari input pengguna.",
		"Normalisasi path dan tolak karakter seperti \"../\".",
		"Jalankan aplikasi dengan izin baca file seminimal mungkin.",
	}},
	"Command Injection": {"Hentikan pemanggilan perintah sistem dari input pengguna.", []string{
		"Ganti pemanggilan shell dengan fungsi library yang setara.",
		"Terima hanya nilai input dari daftar yang diizinkan (whitelist).",
		"Jalankan proses aplikasi tanpa hak root/administrator.",
		"Periksa server untuk tanda kompromi (akun, cron, file baru).",
	}},
	"Request Flooding": {"Terapkan rate limiting dan perlindungan DDoS.", []string{
		"Batasi jumlah request per IP pada endpoint yang diserang.",
		"Cache respons yang sering diminta.",
		"Gunakan layanan proteksi DDoS atau CDN di depan aplikasi.",
		"Pantau kapasitas server saat jam sibuk.",
	}},
	"Akses Tidak Sah": {"Tutup akses publik ke file sensitif dan halaman admin.", []string{
		"Blokir akses ke .env, .git, dan file backup di web server.",
		"Pindahkan file konfigurasi ke luar folder publik.",
		"Batasi halaman admin hanya dari jaringan kantor atau VPN.",
		"Ganti kredensial yang mungkin sudah terbaca.",
	}},
}

var priorityRank = map[string]int{"Segera": 4, "Tinggi": 3, "Sedang": 2, "Rendah": 1}

// Prioritas penanganan: dari tingkat bahaya tertinggi, naik satu tingkat jika kejadiannya sangat sering.
func priorityFor(highest string, count int) string {
	p := map[string]string{"Kritis": "Segera", "Tinggi": "Tinggi", "Sedang": "Sedang", "Rendah": "Rendah"}[highest]
	if count >= 30 {
		switch p {
		case "Sedang":
			p = "Tinggi"
		case "Rendah":
			p = "Sedang"
		}
	}
	if p == "" {
		p = "Rendah"
	}
	return p
}

func buildRecommendations(eps []EndpointSummary) []Recommendation {
	recs := make([]Recommendation, 0, len(eps))
	for _, e := range eps {
		var actions []string
		var steps []string
		for _, t := range e.Types {
			tpl, ok := recTemplates[t]
			if !ok {
				continue
			}
			actions = append(actions, tpl.action)
			for _, s := range tpl.steps {
				if !slices.Contains(steps, s) {
					steps = append(steps, s)
				}
			}
		}
		if len(actions) == 0 {
			actions = []string{"Tinjau log endpoint ini dan blokir IP sumber yang mencurigakan."}
		}
		recs = append(recs, Recommendation{
			Priority: priorityFor(e.Highest, e.Total),
			Issue:    strings.Join(e.Types, " & ") + " pada " + e.App,
			Types:    e.Types,
			App:      e.App,
			Endpoint: e.Endpoint,
			Count:    e.Total,
			Highest:  e.Highest,
			Action:   actions[0],
			Steps:    steps,
		})
	}
	sortRecs(recs)
	return recs
}

// Issue utama untuk laporan umum: dikelompokkan per jenis serangan, dengan daftar aplikasi terdampak.
func buildMainIssues(eps []EndpointSummary) []Recommendation {
	byType := map[string]*Recommendation{}
	var order []string
	for _, e := range eps {
		for _, t := range e.Types {
			r, ok := byType[t]
			if !ok {
				r = &Recommendation{Issue: t, Types: []string{t}, Highest: e.Highest}
				if tpl, ok := recTemplates[t]; ok {
					r.Action = tpl.action
				}
				byType[t] = r
				order = append(order, t)
			}
			r.Count += e.Total
			if sevRank[e.Highest] > sevRank[r.Highest] {
				r.Highest = e.Highest
			}
			if !strings.Contains(", "+r.App+", ", ", "+e.App+", ") {
				if r.App != "" {
					r.App += ", "
				}
				r.App += e.App
			}
		}
	}
	out := make([]Recommendation, 0, len(order))
	for _, t := range order {
		r := byType[t]
		r.Priority = priorityFor(r.Highest, r.Count)
		out = append(out, *r)
	}
	sortRecs(out)
	return out
}

// Prioritas tertinggi dulu, lalu yang paling sering terjadi
func sortRecs(recs []Recommendation) {
	slices.SortStableFunc(recs, func(a, b Recommendation) int {
		if c := cmp.Compare(priorityRank[b.Priority], priorityRank[a.Priority]); c != 0 {
			return c
		}
		return cmp.Compare(b.Count, a.Count)
	})
}
