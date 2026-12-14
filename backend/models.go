package main

import "time"

// Peran: Admin (akses penuh) dan Analis (memantau, menangani alert, dan membuat laporan;
// tidak dapat mengubah aplikasi, konfigurasi notifikasi, akun, atau model).
const (
	RoleAdmin  = "Admin"
	RoleAnalis = "Analis"
)

type User struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	Email        string `json:"email"`
	Active       bool   `json:"active"`
	CreatedAt    string `json:"createdAt"`
	LastLogin    string `json:"lastLogin"`
	PasswordHash string `json:"-"` // PBKDF2-SHA256, lihat security.go
}

type Application struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Desc        string `json:"desc"`
	Method      string `json:"method"` // "webhook" | "worker"
	Connected   bool   `json:"connected"`
	LastEvent   string `json:"lastEvent"`
	EventsToday int    `json:"eventsToday"`
	Endpoint    string `json:"endpoint,omitempty"`
	DBHost      string `json:"dbHost,omitempty"`
	DBTable     string `json:"dbTable,omitempty"`
	APIKeyHash  string `json:"-"`          // SHA-256 dari API key; key asli tidak disimpan
	KeyPreview  string `json:"keyPreview"` // contoh: "sbr_live_••••"
	CreatedAt   string `json:"createdAt"`
}

// setAPIKey menyimpan hash key. Key asli dikembalikan pemanggil ke pengguna sekali saja.
func (a *Application) setAPIKey(k string) {
	a.APIKeyHash = hashKey(k)
	n := min(len(k), 9) // cukup prefiks "sbr_live_" / "sbr_demo_"
	a.KeyPreview = k[:n] + "••••"
}

type LogLine struct {
	T      string `json:"t"`
	Text   string `json:"text"`
	Danger bool   `json:"danger,omitempty"`
	Muted  bool   `json:"muted,omitempty"`
}

type GuideStep struct {
	Title string `json:"title"`
	Desc  string `json:"desc"`
}

type Alert struct {
	ID         string      `json:"id"`
	Time       string      `json:"time"`
	Date       string      `json:"date"`
	App        string      `json:"app"`
	AppID      string      `json:"appId"`
	Type       string      `json:"type"`
	IP         string      `json:"ip"`
	Severity   string      `json:"severity"`
	Status     string      `json:"status"` // "Baru" | "Ditangani" | "Diabaikan"
	Endpoint   string      `json:"endpoint"`
	Requests   string      `json:"requests"`
	Confidence string      `json:"confidence"`
	RiskScore  int         `json:"riskScore"` // LLM-03: skor risiko 0-100
	Engine     string      `json:"engine"`    // "LLM (nama model)" atau "Aturan cadangan"
	Reason     string      `json:"reason"`    // penjelasan klasifikasi
	Note       string      `json:"note"`
	Log        []LogLine   `json:"log"`
	Guide      []GuideStep `json:"guide"`
	Checked    []bool      `json:"checked"`
	CreatedAt  time.Time   `json:"createdAt"`
}

type Notification struct {
	AlertID   string    `json:"alertId"`
	Title     string    `json:"title"`
	App       string    `json:"app"`
	Severity  string    `json:"severity"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"-"`
	Ago       string    `json:"ago"` // dihitung saat response
}

type ExportEntry struct {
	File    string `json:"file"`
	Kind    string `json:"kind"`
	Period  string `json:"period"`
	App     string `json:"app"`
	Format  string `json:"format"`
	Created string `json:"created"`
}

type ClassCount struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
	Color string `json:"color"`
}

type TypeSummary struct {
	Type   string `json:"type"`
	Total  int    `json:"total"`
	Kritis int    `json:"Kritis"`
	Tinggi int    `json:"Tinggi"`
}

type ReportSummary struct {
	Period          string            `json:"period"`
	App             string            `json:"app"`
	TotalEvents     int               `json:"totalEvents"`
	TotalAlerts     int               `json:"totalAlerts"`
	BySeverity      map[string]int    `json:"bySeverity"`
	ByType          []TypeSummary     `json:"byType"`
	TopEndpoints    []EndpointSummary `json:"topEndpoints"`
	Recommendations []Recommendation  `json:"recommendations"` // per issue (laporan rinci)
	MainIssues      []Recommendation  `json:"mainIssues"`      // per jenis serangan (laporan umum)
}

// Endpoint yang paling sering diserang dalam periode laporan.
type EndpointSummary struct {
	Endpoint string   `json:"endpoint"`
	App      string   `json:"app"`
	AppID    string   `json:"appId"`
	Total    int      `json:"total"`
	Types    []string `json:"types"`
	Highest  string   `json:"highest"` // tingkat bahaya tertinggi
	Last     string   `json:"last"`
}
