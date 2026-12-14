package main

import (
	"math"
	"net/http"
)

// Data dashboard. Selain statistik, dikirim juga:
//   - series traffic Hari/Minggu/Bulan, dipisah menjadi event normal dan anomali
//   - ringkasan per aplikasi dengan traffic per jam (line chart di kartu aplikasi)

// split memisahkan total event menjadi normal (total - anomali) dan anomali.
func split(total, anomaly []int) map[string][]int {
	normal := make([]int, len(total))
	for i := range total {
		normal[i] = max(0, total[i]-anomaly[i])
	}
	return map[string][]int{"normal": normal, "anomaly": anomaly}
}

// series membuat data mock yang stabil (tidak berubah tiap request) untuk Minggu/Bulan.
func series(n int, base, amp, phase float64) []int {
	out := make([]int, n)
	for i := range out {
		v := base + amp*math.Sin(float64(i)*0.9+phase) + amp*0.4*math.Sin(float64(i)*2.3+phase*2)
		out[i] = int(math.Round(v))
	}
	return out
}

type AppHour struct {
	N   int    `json:"n"`             // jumlah event pada jam tersebut
	Sev string `json:"sev,omitempty"` // tingkat bahaya tertinggi alert pada jam tersebut
}

type AppSummary struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Method      string    `json:"method"`
	Connected   bool      `json:"connected"`
	LastEvent   string    `json:"lastEvent"`
	EventsToday int       `json:"eventsToday"`
	Alerts      int       `json:"alerts"`     // seluruh alert aplikasi
	OpenAlerts  int       `json:"openAlerts"` // status Baru
	Hours       []AppHour `json:"hours"`      // 24 jam
}

func (api *API) dashboard(w http.ResponseWriter, r *http.Request) {
	s := api.s
	s.mu.RLock()
	defer s.mu.RUnlock()

	total, disconnected, connected, criticalOpen, highOpen := 0, 0, 0, 0, 0
	for _, a := range s.apps {
		total += a.EventsToday
		if a.Connected {
			connected++
		} else {
			disconnected++
		}
	}
	for _, a := range s.alerts {
		if a.Status != "Baru" {
			continue
		}
		switch a.Severity {
		case "Kritis":
			criticalOpen++
		case "Tinggi":
			highOpen++
		}
	}

	classes := make([]ClassCount, 0, len(dashboardTypes))
	for _, t := range dashboardTypes {
		classes = append(classes, ClassCount{Type: t, Count: s.classBase[t], Color: classColors[t]})
	}

	// Ringkasan per aplikasi: event per jam = traffic total x porsi aplikasi;
	// jam yang memiliki alert diberi tingkat bahaya tertingginya.
	apps := make([]AppSummary, 0, len(s.apps))
	for _, a := range s.apps {
		sum := AppSummary{ID: a.ID, Name: a.Name, Method: a.Method, Connected: a.Connected, LastEvent: a.LastEvent,
			EventsToday: a.EventsToday, Hours: make([]AppHour, 24)}
		share := 0.0
		if total > 0 {
			share = float64(a.EventsToday) / float64(total)
		}
		for h := range sum.Hours {
			n := int(math.Round(float64(s.traffic[h]) * share))
			if !a.Connected && h > 8 { // aplikasi terputus sejak pagi
				n = 0
			}
			sum.Hours[h].N = n
		}
		for _, al := range s.alerts {
			if al.AppID != a.ID {
				continue
			}
			sum.Alerts++
			if al.Status == "Baru" {
				sum.OpenAlerts++
			}
			h := al.CreatedAt.Hour()
			if sevRank[al.Severity] > sevRank[sum.Hours[h].Sev] {
				sum.Hours[h].Sev = al.Severity
			}
			if sum.Hours[h].N == 0 {
				sum.Hours[h].N = 1
			}
		}
		apps = append(apps, sum)
	}

	writeJSON(w, 200, map[string]any{
		"stats": map[string]any{
			"totalEventsToday": total, "eventsGrowth": s.eventsGrowth, "criticalOpen": criticalOpen, "highOpen": highOpen,
			"high24h": s.high24h, "appCount": len(s.apps), "connected": connected, "disconnected": disconnected,
			"alertsThisMonth": s.report.TotalAlerts,
		},
		"traffic": s.traffic, // dipertahankan untuk kompatibilitas
		"series": map[string]any{
			"day":   split(s.traffic, s.anomaly),
			"week":  split(append(series(6, 1180, 160, 0.4), total), append(series(6, 120, 60, 1.1), sum(s.anomaly))),
			"month": split(series(30, 1150, 180, 0.2), series(30, 110, 70, 2.4)),
		},
		"classification": classes,
		"apps":           apps,
	})
}

func sum(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}
