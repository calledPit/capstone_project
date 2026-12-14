package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// Unduh laporan yang sudah diekspor: file dibuat ulang dari data saat diunduh (PDF atau CSV).

var reportSeverities = []string{"Kritis", "Tinggi", "Sedang", "Rendah"}

func (api *API) downloadExport(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	api.s.mu.RLock()
	var entry *ExportEntry
	for i := range api.s.exports {
		if api.s.exports[i].File == name {
			entry = &api.s.exports[i]
			break
		}
	}
	if entry == nil {
		api.s.mu.RUnlock()
		writeErr(w, 404, "File laporan tidak ditemukan.")
		return
	}
	e := *entry
	rep := api.s.buildReport(e.Period, e.App)
	var events []Alert
	if e.Kind == "Rinci" {
		for _, a := range api.s.sortedAlerts() {
			if e.App == "" || e.App == "Semua aplikasi" || a.App == e.App {
				events = append(events, *a)
			}
		}
	}
	api.s.mu.RUnlock()

	var body []byte
	if e.Format == "CSV" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		body = reportCSV(e, rep, events)
	} else {
		w.Header().Set("Content-Type", "application/pdf")
		body = reportPDF(e, rep, events)
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, e.File))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(body)
}

// ---------- PDF ----------

var (
	cInk    = hexColor("#1e1b2e")
	cMuted  = hexColor("#6b6880")
	cBorder = hexColor("#e4e1ee")
	cSoft   = hexColor("#f6f5fa")
	cBrand  = hexColor("#6d28d9")
	cSev    = map[string]rgb{"Kritis": hexColor("#dc2626"), "Tinggi": hexColor("#f97316"), "Sedang": hexColor("#94a3b8"), "Rendah": hexColor("#cbd5e1")}
	cSevTxt = map[string]rgb{"Kritis": hexColor("#dc2626"), "Tinggi": hexColor("#ea580c"), "Sedang": hexColor("#b45309"), "Rendah": hexColor("#64748b")}
	cPrio   = map[string]rgb{"Segera": hexColor("#dc2626"), "Tinggi": hexColor("#ea580c"), "Sedang": hexColor("#b45309"), "Rendah": hexColor("#64748b")}
)

const contentW = pageW - 2*pMargin

func reportPDF(e ExportEntry, rep ReportSummary, events []Alert) []byte {
	d := newPDF()
	right := pageW - pMargin

	// Kop laporan
	d.text(pMargin, 66, 18, fontBold, cBrand, "SiberSentri")
	d.text(pMargin, 82, 9, fontRegular, cMuted, "Laporan Keamanan | Laporan "+strings.ToLower(e.Kind))
	d.textRight(right, 62, 11, fontBold, cInk, rep.Period)
	d.textRight(right, 76, 9, fontRegular, cMuted, rep.App)
	d.textRight(right, 88, 8, fontRegular, cMuted, "Dibuat "+e.Created)
	d.line(pMargin, 98, right, 98, cBorder)
	d.y = 112

	// Angka utama
	boxW := (contentW - 20) / 3
	for i, s := range [][2]string{
		{"Total event", formatThousands(rep.TotalEvents)},
		{"Total alert", strconv.Itoa(rep.TotalAlerts)},
		{"Alert Kritis", strconv.Itoa(rep.BySeverity["Kritis"])},
	} {
		x := pMargin + float64(i)*(boxW+10)
		d.strokeRect(x, d.y, boxW, 46, cBorder)
		d.text(x+10, d.y+16, 8, fontRegular, cMuted, s[0])
		d.text(x+10, d.y+37, 16, fontBold, cInk, s[1])
	}
	d.y += 46

	// Alert per tingkat bahaya
	sectionTitle(d, "Alert per tingkat bahaya", "", 4*17)
	maxSev := 1
	for _, s := range reportSeverities {
		maxSev = max(maxSev, rep.BySeverity[s])
	}
	trackX, trackW := pMargin+58, contentW-58-36
	for _, s := range reportSeverities {
		n := rep.BySeverity[s]
		d.text(pMargin, d.y+11, 9, fontRegular, cInk, s)
		d.fillRect(trackX, d.y+5, trackW, 7, cSoft)
		d.fillRect(trackX, d.y+5, max(trackW*0.03, trackW*float64(n)/float64(maxSev)), 7, cSev[s])
		d.textRight(right, d.y+11, 9, fontBold, cInk, strconv.Itoa(n))
		d.y += 17
	}

	// Rekomendasi
	detailed := e.Kind == "Rinci"
	recs := rep.MainIssues
	note := "Tiga jenis serangan yang paling perlu ditindaklanjuti pada periode ini."
	if detailed {
		recs = rep.Recommendations
		note = "Rekomendasi per issue, diurutkan dari prioritas penanganan tertinggi. Prioritas dihitung dari tingkat bahaya tertinggi dan frekuensi kejadian."
	} else if len(recs) > 3 {
		recs = recs[:3]
	}
	sectionTitle(d, "Rekomendasi", note, 70)
	if len(recs) == 0 {
		emptyRow(d, "Tidak ada issue yang perlu ditindaklanjuti.")
	}
	for i, rc := range recs {
		drawRecommendation(d, i+1, rc, detailed)
	}

	// Endpoint
	eps := rep.TopEndpoints
	epNote := "Seluruh endpoint yang menjadi sasaran serangan pada periode ini."
	if !detailed {
		epNote = "Lima endpoint teratas. Pilih laporan rinci untuk daftar lengkap."
		if len(eps) > 5 {
			eps = eps[:5]
		}
	}
	sectionTitle(d, "Endpoint paling sering diserang", epNote, tableKeep(len(eps)))
	epCols := []tcol{{"Endpoint", .32, false, fontMono}, {"Aplikasi", .2, false, fontRegular}, {"Jenis serangan", .33, false, fontRegular}, {"Jumlah", .15, true, fontBold}}
	if detailed {
		epCols = []tcol{{"Endpoint", .25, false, fontMono}, {"Aplikasi", .16, false, fontRegular}, {"Jenis serangan", .23, false, fontRegular}, {"Jumlah", .09, true, fontBold}, {"Tertinggi", .11, false, fontRegular}, {"Terakhir", .16, false, fontRegular}}
	}
	var epRows [][]string
	for _, ep := range eps {
		row := []string{ep.Endpoint, ep.App, strings.Join(ep.Types, ", "), strconv.Itoa(ep.Total)}
		if detailed {
			row = append(row, ep.Highest, ep.Last)
		}
		epRows = append(epRows, row)
	}
	table(d, epCols, epRows, "Tidak ada endpoint yang diserang.")

	if detailed {
		sectionTitle(d, "Daftar event", fmt.Sprintf("%d alert, terbaru di atas.", len(events)), tableKeep(len(events)))
		cols := []tcol{{"Waktu", .12, false, fontRegular}, {"Aplikasi", .14, false, fontRegular}, {"Jenis", .15, false, fontRegular}, {"Endpoint", .23, false, fontMono}, {"Sumber IP", .15, false, fontRegular}, {"Tingkat", .09, false, fontRegular}, {"Status", .12, false, fontRegular}}
		var rows [][]string
		for _, a := range events {
			rows = append(rows, []string{a.Date + " " + a.Time, a.App, a.Type, a.Endpoint, a.IP, a.Severity, a.Status})
		}
		table(d, cols, rows, "Tidak ada event pada periode ini.")
	} else {
		sectionTitle(d, "Ringkasan per jenis ancaman", "", tableKeep(len(rep.ByType)))
		var rows [][]string
		for _, t := range rep.ByType {
			rows = append(rows, []string{t.Type, strconv.Itoa(t.Total), strconv.Itoa(t.Kritis), strconv.Itoa(t.Tinggi)})
		}
		table(d, []tcol{{"Jenis ancaman", .46, false, fontRegular}, {"Jumlah", .18, true, fontRegular}, {"Kritis", .18, true, fontRegular}, {"Tinggi", .18, true, fontRegular}}, rows, "")
	}

	return d.bytes(func(d *pdfDoc, page, total int) {
		y := pageH - 30
		d.line(pMargin, y-12, right, y-12, cBorder)
		d.text(pMargin, y, 7.5, fontRegular, cMuted, fmt.Sprintf("SiberSentri · Laporan %s · %s · %s", strings.ToLower(e.Kind), rep.Period, rep.App))
		d.textRight(right, y, 7.5, fontRegular, cMuted, fmt.Sprintf("Halaman %d dari %d", page, total))
	})
}

// sectionTitle menulis judul bagian. keep = tinggi isi awal yang harus ikut di halaman yang sama,
// supaya judul tidak tertinggal sendirian di bawah halaman.
func sectionTitle(d *pdfDoc, title, note string, keep float64) {
	lines := []string{}
	if note != "" {
		lines = wrap(note, 8.5, fontRegular, contentW)
	}
	d.ensure(38 + float64(len(lines))*11 + keep)
	d.y += 24
	d.text(pMargin, d.y, 11, fontBold, cInk, title)
	d.y += 6
	for _, l := range lines {
		d.y += 11
		d.text(pMargin, d.y, 8.5, fontRegular, cMuted, l)
	}
	d.y += 8
}

func emptyRow(d *pdfDoc, msg string) {
	d.ensure(30)
	d.strokeRect(pMargin, d.y, contentW, 26, cBorder)
	d.text(pMargin+(contentW-textWidth(msg, 9, fontRegular))/2, d.y+16, 9, fontRegular, cMuted, msg)
	d.y += 26
}

func drawRecommendation(d *pdfDoc, n int, rc Recommendation, detailed bool) {
	const pad = 9.0
	prio := "Prioritas " + rc.Priority
	titleLines := wrap(fmt.Sprintf("%d. %s", n, rc.Issue), 10, fontBold, contentW-2*pad-textWidth(prio, 8.5, fontBold)-12)
	var body []string
	if detailed {
		for _, s := range rc.Steps {
			for j, l := range wrap(s, 9, fontRegular, contentW-2*pad-12) {
				if j == 0 {
					l = "• " + l
				} else {
					l = "   " + l
				}
				body = append(body, l)
			}
		}
	} else {
		body = wrap(rc.Action, 9, fontRegular, contentW-2*pad)
	}
	h := pad + float64(len(titleLines))*13 + 12 + 4 + float64(len(body))*12 + pad - 2
	d.ensure(h + 6)
	x, y := pMargin, d.y
	d.strokeRect(x, y, contentW, h, cBorder)

	ty := y + pad + 9
	for _, l := range titleLines {
		d.text(x+pad, ty, 10, fontBold, cInk, l)
		ty += 13
	}
	d.textRight(x+contentW-pad, y+pad+9, 8.5, fontBold, cPrio[rc.Priority], rc.Priority)
	d.textRight(x+contentW-pad-textWidth(rc.Priority, 8.5, fontBold)-3, y+pad+9, 8.5, fontRegular, cMuted, "Prioritas")

	my := ty - 1
	if detailed {
		d.text(x+pad, my, 8.5, fontMono, cMuted, rc.Endpoint)
		ex := x + pad + textWidth(rc.Endpoint, 8.5, fontMono)
		d.text(ex, my, 8.5, fontRegular, cMuted, fmt.Sprintf(" · %d kejadian · tingkat tertinggi %s", rc.Count, rc.Highest))
	} else {
		meta := fmt.Sprintf("Aplikasi terdampak: %s · %d kejadian", rc.App, rc.Count)
		d.text(x+pad, my, 8.5, fontRegular, cMuted, meta)
	}

	by := my + 16
	for _, l := range body {
		d.text(x+pad, by, 9, fontRegular, cInk, l)
		by += 12
	}
	d.y = y + h + 6
}

// tableKeep: tabel pendek dijaga utuh dalam satu halaman; tabel panjang cukup header + 2 baris.
func tableKeep(rows int) float64 {
	if est := 18 + float64(rows)*20; est <= 260 {
		return est
	}
	return 58
}

type tcol struct {
	title string
	frac  float64 // bagian dari lebar konten
	right bool
	font  pdfFont
}

func table(d *pdfDoc, cols []tcol, rows [][]string, empty string) {
	header := func() {
		d.fillRect(pMargin, d.y, contentW, 18, cSoft)
		x := pMargin
		for _, c := range cols {
			w := c.frac * contentW
			t := strings.ToUpper(c.title)
			if c.right {
				d.textRight(x+w-6, d.y+12, 7, fontBold, cMuted, t)
			} else {
				d.text(x+6, d.y+12, 7, fontBold, cMuted, t)
			}
			x += w
		}
		d.y += 18
	}
	d.ensure(tableKeep(len(rows)))
	header()
	if len(rows) == 0 && empty != "" {
		emptyRow(d, empty)
		return
	}
	for _, row := range rows {
		cells := make([][]string, len(cols))
		lines := 1
		for i, c := range cols {
			size := cellSize(c.font)
			cells[i] = wrap(row[i], size, c.font, c.frac*contentW-12)
			lines = max(lines, len(cells[i]))
		}
		h := float64(lines)*11 + 9
		if d.y+h > pageH-pMargin-20 {
			d.addPage()
			header()
		}
		x := pMargin
		for i, c := range cols {
			w := c.frac * contentW
			color := cInk
			if c.title == "Tingkat" || c.title == "Tertinggi" {
				if sc, ok := cSevTxt[row[i]]; ok {
					color = sc
				}
			}
			for j, l := range cells[i] {
				ly := d.y + 13 + float64(j)*11
				if c.right {
					d.textRight(x+w-6, ly, cellSize(c.font), c.font, color, l)
				} else {
					d.text(x+6, ly, cellSize(c.font), c.font, color, l)
				}
			}
			x += w
		}
		d.y += h
		d.line(pMargin, d.y, pMargin+contentW, d.y, cBorder)
	}
}

// Ukuran huruf sel tabel: Courier lebih lebar sehingga dibuat sedikit lebih kecil.
func cellSize(f pdfFont) float64 {
	if f == fontMono {
		return 7.5
	}
	return 8
}

func formatThousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

// ---------- CSV ----------

// csvSafe mencegah formula injection saat CSV dibuka di Excel (data endpoint/IP berasal dari penyerang).
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func reportCSV(e ExportEntry, rep ReportSummary, events []Alert) []byte {
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // BOM agar Excel membaca UTF-8
	w := csv.NewWriter(&buf)
	put := func(cells ...string) {
		for i := range cells {
			cells[i] = csvSafe(cells[i])
		}
		w.Write(cells)
	}

	put("Laporan Keamanan SiberSentri")
	put("Jenis laporan", e.Kind)
	put("Periode", rep.Period)
	put("Aplikasi", rep.App)
	put("Dibuat", e.Created)
	put()
	put("Ringkasan")
	put("Total event", strconv.Itoa(rep.TotalEvents))
	put("Total alert", strconv.Itoa(rep.TotalAlerts))
	for _, s := range reportSeverities {
		put("Alert "+s, strconv.Itoa(rep.BySeverity[s]))
	}

	put()
	put("Rekomendasi")
	if e.Kind == "Rinci" {
		put("No", "Prioritas", "Issue", "Aplikasi", "Endpoint", "Kejadian", "Tingkat tertinggi", "Langkah penanganan")
		for i, rc := range rep.Recommendations {
			put(strconv.Itoa(i+1), rc.Priority, rc.Issue, rc.App, rc.Endpoint, strconv.Itoa(rc.Count), rc.Highest, strings.Join(rc.Steps, " | "))
		}
	} else {
		put("No", "Prioritas", "Jenis serangan", "Aplikasi terdampak", "Kejadian", "Saran tindakan")
		for i, rc := range rep.MainIssues {
			if i == 3 {
				break
			}
			put(strconv.Itoa(i+1), rc.Priority, rc.Issue, rc.App, strconv.Itoa(rc.Count), rc.Action)
		}
	}

	put()
	put("Endpoint paling sering diserang")
	put("Endpoint", "Aplikasi", "Jenis serangan", "Jumlah", "Tertinggi", "Terakhir")
	for _, ep := range rep.TopEndpoints {
		put(ep.Endpoint, ep.App, strings.Join(ep.Types, ", "), strconv.Itoa(ep.Total), ep.Highest, ep.Last)
	}

	put()
	if e.Kind == "Rinci" {
		put("Daftar event")
		put("ID", "Tanggal", "Waktu", "Aplikasi", "Jenis", "Endpoint", "Sumber IP", "Tingkat", "Status")
		for _, a := range events {
			put(a.ID, a.Date, a.Time, a.App, a.Type, a.Endpoint, a.IP, a.Severity, a.Status)
		}
	} else {
		put("Ringkasan per jenis ancaman")
		put("Jenis ancaman", "Jumlah", "Kritis", "Tinggi")
		for _, t := range rep.ByType {
			put(t.Type, strconv.Itoa(t.Total), strconv.Itoa(t.Kritis), strconv.Itoa(t.Tinggi))
		}
	}
	w.Flush()
	return buf.Bytes()
}
