package main

import (
	"bytes"
	"fmt"
	"strings"
)

// Penulis PDF minimal (tanpa library luar): halaman A4, font standar Helvetica / Helvetica-Bold / Courier
// dengan WinAnsiEncoding, teks, garis, dan kotak. Cukup untuk laporan tabel sederhana.
// Koordinat memakai titik (pt) dari kiri-atas halaman.

const (
	pageW   = 595.28
	pageH   = 841.89
	pMargin = 48.0
)

type pdfFont int

const (
	fontRegular pdfFont = iota
	fontBold
	fontMono
)

type rgb [3]float64

func hexColor(s string) rgb {
	var r, g, b int
	fmt.Sscanf(strings.TrimPrefix(s, "#"), "%02x%02x%02x", &r, &g, &b)
	return rgb{float64(r) / 255, float64(g) / 255, float64(b) / 255}
}

type pdfDoc struct {
	pages []*bytes.Buffer
	cur   *bytes.Buffer
	y     float64 // posisi kursor vertikal untuk tata letak mengalir
}

func newPDF() *pdfDoc {
	d := &pdfDoc{}
	d.addPage()
	return d
}

func (d *pdfDoc) addPage() {
	d.cur = &bytes.Buffer{}
	d.pages = append(d.pages, d.cur)
	d.y = pMargin
}

// ensure memulai halaman baru jika ruang yang tersisa kurang dari h.
func (d *pdfDoc) ensure(h float64) {
	if d.y+h > pageH-pMargin-20 { // 20pt untuk footer
		d.addPage()
	}
}

func (d *pdfDoc) text(x, y, size float64, f pdfFont, c rgb, s string) {
	fmt.Fprintf(d.cur, "BT /F%d %.2f Tf %.3f %.3f %.3f rg %.2f %.2f Td (%s) Tj ET\n",
		int(f)+1, size, c[0], c[1], c[2], x, pageH-y, pdfEscape(winAnsi(s)))
}

// textRight menulis teks rata kanan pada posisi x.
func (d *pdfDoc) textRight(x, y, size float64, f pdfFont, c rgb, s string) {
	d.text(x-textWidth(s, size, f), y, size, f, c, s)
}

func (d *pdfDoc) fillRect(x, y, w, h float64, c rgb) {
	fmt.Fprintf(d.cur, "%.3f %.3f %.3f rg %.2f %.2f %.2f %.2f re f\n", c[0], c[1], c[2], x, pageH-y-h, w, h)
}

func (d *pdfDoc) strokeRect(x, y, w, h float64, c rgb) {
	fmt.Fprintf(d.cur, "%.3f %.3f %.3f RG 0.6 w %.2f %.2f %.2f %.2f re S\n", c[0], c[1], c[2], x, pageH-y-h, w, h)
}

func (d *pdfDoc) line(x1, y1, x2, y2 float64, c rgb) {
	fmt.Fprintf(d.cur, "%.3f %.3f %.3f RG 0.6 w %.2f %.2f m %.2f %.2f l S\n", c[0], c[1], c[2], x1, pageH-y1, x2, pageH-y2)
}

// bytes menyusun file PDF lengkap. footer dipanggil per halaman (nomor halaman, total halaman).
func (d *pdfDoc) bytes(footer func(d *pdfDoc, page, total int)) []byte {
	for i, p := range d.pages {
		d.cur = p
		footer(d, i+1, len(d.pages))
	}

	var out bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")

	n := len(d.pages)
	// 1 katalog, 2 daftar halaman, 3-5 font, lalu pasangan (halaman, konten)
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	kids := make([]string, n)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", 6+i*2)
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n))
	for _, f := range []string{"Helvetica", "Helvetica-Bold", "Courier"} {
		obj(fmt.Sprintf("<< /Type /Font /Subtype /Type1 /BaseFont /%s /Encoding /WinAnsiEncoding >>", f))
	}
	for i, p := range d.pages {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /Font << /F1 3 0 R /F2 4 0 R /F3 5 0 R >> >> /Contents %d 0 R >>",
			pageW, pageH, 7+i*2))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", p.Len(), p.String()))
	}

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return out.Bytes()
}

// ---------- Teks ----------

var winAnsiExtra = map[rune]byte{
	'•': 0x95, '–': 0x96, '—': 0x97, '…': 0x85, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '€': 0x80,
}

// winAnsi mengubah string UTF-8 ke byte WinAnsi; karakter di luar tabel diganti "?".
func winAnsi(s string) string {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 32 && r < 127, r >= 0xA0 && r <= 0xFF:
			b = append(b, byte(r))
		case winAnsiExtra[r] != 0:
			b = append(b, winAnsiExtra[r])
		default:
			b = append(b, '?')
		}
	}
	return string(b)
}

func pdfEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(s)
}

// Lebar glyph (per 1000 unit) untuk ASCII 32..126, dari metrik standar Adobe.
var helvW = []int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
	1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
	333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556,
	556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
}

var helvBoldW = []int{
	278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611,
	975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556,
	333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611,
	611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584,
}

func textWidth(s string, size float64, f pdfFont) float64 {
	enc := winAnsi(s)
	if f == fontMono {
		return float64(len(enc)) * 600 * size / 1000
	}
	table := helvW
	if f == fontBold {
		table = helvBoldW
	}
	total := 0
	for i := 0; i < len(enc); i++ {
		c := enc[i]
		switch {
		case c >= 32 && c <= 126:
			total += table[c-32]
		case c == 0x95:
			total += 350
		case c == 0xB7:
			total += 278
		default:
			total += 556
		}
	}
	return float64(total) * size / 1000
}

// wrap memecah teks menjadi baris yang muat dalam lebar maxW.
// Kata yang lebih panjang dari satu baris (mis. path endpoint) dipotong per karakter.
func wrap(s string, size float64, f pdfFont, maxW float64) []string {
	var words []string
	for _, w := range strings.Fields(s) {
		words = append(words, splitLong(w, size, f, maxW)...)
	}
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	cur := words[0]
	for _, w := range words[1:] {
		if textWidth(cur+" "+w, size, f) <= maxW {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			cur = w
		}
	}
	return append(lines, cur)
}

func splitLong(w string, size float64, f pdfFont, maxW float64) []string {
	var parts []string
	for textWidth(w, size, f) > maxW {
		rs := []rune(w)
		n := len(rs) - 1
		for n > 1 && textWidth(string(rs[:n]), size, f) > maxW {
			n--
		}
		parts = append(parts, string(rs[:n]))
		w = string(rs[n:])
	}
	return append(parts, w)
}
