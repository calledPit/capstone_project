package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/mail"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Konfigurasi Notifikasi (masukan usability testing P1):
// alert diteruskan ke Telegram / email sesuai penerima, jenis serangan, dan tingkat bahaya.
//
// Kanal dikonfigurasi dari halaman Konfigurasi Notifikasi:
//   - Telegram: token bot dari @BotFather (awal bisa diisi env SIBERSENTRI_TELEGRAM_TOKEN)
//   - Email: server SMTP (host, port, keamanan, akun, alamat pengirim)
// Kanal yang belum dikonfigurasi tetap berjalan dalam mode simulasi (hanya dicatat).
// Rahasia (token, password) tidak pernah dikirim balik ke browser dan disimpan terenkripsi
// AES-256-GCM di file database (security.go, persist.go).

type TelegramConfig struct {
	Token   string
	BotName string // diisi setelah uji koneksi berhasil (getMe)
}

type SMTPConfig struct {
	Host     string
	Port     int
	Security string // "starttls" | "ssl" | "none"
	Username string
	Password string
	From     string
	FromName string
}

type Channel struct {
	ID       string         `json:"id"` // "telegram" | "email"
	Name     string         `json:"name"`
	Enabled  bool           `json:"enabled"`
	Live     bool           `json:"live"`     // true = benar-benar mengirim
	Verified bool           `json:"verified"` // uji koneksi terakhir berhasil
	Status   string         `json:"status"`
	Config   map[string]any `json:"config"` // tampilan konfigurasi tanpa rahasia
}

type Recipient struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Channel     string   `json:"channel"`
	Target      string   `json:"target"` // chat ID / @username Telegram, atau alamat email
	Types       []string `json:"types"`  // kosong = semua jenis serangan
	MinSeverity string   `json:"minSeverity"`
	Active      bool     `json:"active"`
}

type Delivery struct {
	ID        string `json:"id"`
	Time      string `json:"time"`
	AlertID   string `json:"alertId"` // kosong untuk pesan uji
	Title     string `json:"title"`
	Recipient string `json:"recipient"`
	Channel   string `json:"channel"`
	Target    string `json:"target"`
	Status    string `json:"status"` // "Terkirim" | "Disimulasikan" | "Gagal" | "Mengirim"
	Detail    string `json:"detail,omitempty"`
}

var sevRank = map[string]int{"Rendah": 1, "Sedang": 2, "Tinggi": 3, "Kritis": 4}

var (
	reTelegramTarget = regexp.MustCompile(`^(-?[1-9]\d{4,14}|@[A-Za-z][A-Za-z0-9_]{4,31})$`)
	rePhone          = regexp.MustCompile(`^(\+|0)[\d\s-]{8,16}$`)
	reBotToken       = regexp.MustCompile(`^\d{6,12}:[A-Za-z0-9_-]{30,}$`)
	reHost           = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	publicURL        = envOr("SIBERSENTRI_PUBLIC_URL", "https://sibersentri.puspita.dev")
	tgClient         = &http.Client{Timeout: 10 * time.Second}
)

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func mask(secret string) string {
	if secret == "" {
		return ""
	}
	if len(secret) <= 4 {
		return "••••"
	}
	return "••••" + secret[len(secret)-4:]
}

func (c SMTPConfig) ready() bool { return c.Host != "" && c.From != "" }

// refreshChannels menghitung ulang status dan tampilan konfigurasi kanal. Dipanggil dengan s.mu terkunci.
func (s *Store) refreshChannels() {
	tg, em := s.channelByID("telegram"), s.channelByID("email")

	tg.Live = s.tg.Token != ""
	switch {
	case !tg.Live:
		tg.Status = "Belum dikonfigurasi, pengiriman disimulasikan"
	case s.tg.BotName != "":
		tg.Status = "Terhubung ke @" + s.tg.BotName
	default:
		tg.Status = "Token tersimpan, belum diuji"
	}
	tg.Config = map[string]any{"tokenSet": s.tg.Token != "", "tokenPreview": mask(s.tg.Token), "botName": s.tg.BotName}

	em.Live = s.smtp.ready()
	switch {
	case !em.Live:
		em.Status = "Belum dikonfigurasi, pengiriman disimulasikan"
	case em.Verified:
		em.Status = fmt.Sprintf("Terhubung ke %s:%d", s.smtp.Host, s.smtp.Port)
	default:
		em.Status = fmt.Sprintf("SMTP %s:%d tersimpan, belum diuji", s.smtp.Host, s.smtp.Port)
	}
	em.Config = map[string]any{
		"host": s.smtp.Host, "port": s.smtp.Port, "security": s.smtp.Security, "username": s.smtp.Username,
		"passwordSet": s.smtp.Password != "", "from": s.smtp.From, "fromName": s.smtp.FromName,
	}
}

func (s *Store) seedNotify() {
	s.tg = TelegramConfig{Token: strings.TrimSpace(os.Getenv("SIBERSENTRI_TELEGRAM_TOKEN"))}
	s.smtp = SMTPConfig{Port: 587, Security: "starttls", FromName: "SiberSentri"}
	s.channels = []*Channel{{ID: "telegram", Name: "Telegram", Enabled: true}, {ID: "email", Name: "Email (SMTP)", Enabled: true}}
	s.refreshChannels()

	s.recipients = []*Recipient{
		{ID: "rcp-1", Name: "Raka (Tim IT)", Channel: "telegram", Target: "@raka_it", MinSeverity: "Tinggi", Active: true},
		{ID: "rcp-2", Name: "Raka (Tim IT)", Channel: "email", Target: "raka@perusahaan.com", MinSeverity: "Sedang", Active: true},
		{ID: "rcp-3", Name: "Manajer IT", Channel: "email", Target: "manajer.it@perusahaan.com", MinSeverity: "Kritis", Active: true},
		{ID: "rcp-4", Name: "Tim Developer", Channel: "email", Target: "dev@perusahaan.com",
			Types: []string{"SQL Injection", "XSS", "Path Traversal", "Command Injection"}, MinSeverity: "Sedang", Active: true},
		{ID: "rcp-5", Name: "Grup Telegram Keamanan", Channel: "telegram", Target: "-1001234567890", MinSeverity: "Kritis", Active: false},
	}
	for _, r := range s.recipients {
		if r.Types == nil {
			r.Types = []string{} // dikirim sebagai [] (semua jenis), bukan null
		}
	}
	s.recipientSeq = len(s.recipients)

	// Riwayat awal dari alert contoh: selalu simulasi, agar penerima contoh tidak benar-benar dikirimi pesan
	for _, a := range s.sortedAlerts() {
		if a.Status == "Baru" {
			s.dispatchWith(a, false)
		}
	}
}

// matches menentukan apakah alert perlu dikirim ke penerima.
// Alert Kritis selalu dikirim ke semua penerima aktif.
func (r *Recipient) matches(a *Alert) bool {
	if !r.Active {
		return false
	}
	if a.Severity == "Kritis" {
		return true
	}
	if sevRank[a.Severity] < sevRank[r.MinSeverity] {
		return false
	}
	return len(r.Types) == 0 || slices.Contains(r.Types, a.Type)
}

func (s *Store) channelByID(id string) *Channel {
	for _, c := range s.channels {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func alertMessage(a *Alert) string {
	return fmt.Sprintf("[SiberSentri] Alert %s: %s\nAplikasi: %s\nEndpoint: %s\nSumber IP: %s\nWaktu: %s %s\n\n%s\n\nDetail: %s/alerts/%s",
		a.Severity, a.Type, a.App, a.Endpoint, a.IP, a.Date, a.Time, a.Reason, publicURL, a.ID)
}

// dispatch meneruskan alert ke penerima yang cocok. Harus dipanggil dengan s.mu terkunci.
func (s *Store) dispatch(a *Alert) { s.dispatchWith(a, true) }

// dispatchWith: live=false memaksa simulasi. Pengiriman sungguhan berjalan di goroutine
// agar request webhook tidak menunggu Telegram / server SMTP.
func (s *Store) dispatchWith(a *Alert, live bool) {
	for _, r := range s.recipients {
		ch := s.channelByID(r.Channel)
		if ch == nil || !ch.Enabled || !r.matches(a) {
			continue
		}
		title := fmt.Sprintf("Alert %s: %s · %s", a.Severity, a.Type, a.App)
		d := s.addDelivery(Delivery{Time: a.Time, AlertID: a.ID, Title: title,
			Recipient: r.Name, Channel: r.Channel, Target: r.Target, Status: "Disimulasikan"})
		if !live || !ch.Live {
			continue
		}
		d.Status = "Mengirim"
		// Salin nilai selagi kunci dipegang; goroutine tidak boleh membaca Store langsung
		msg, to := alertMessage(a), r.Target
		switch r.Channel {
		case "telegram":
			token := s.tg.Token
			go s.finishDelivery(d.ID, func() error { return sendTelegram(token, to, msg) })
		case "email":
			cfg := s.smtp
			go s.finishDelivery(d.ID, func() error { return sendEmail(cfg, to, "[SiberSentri] "+title, msg) })
		}
	}
}

func (s *Store) addDelivery(d Delivery) *Delivery {
	s.deliverySeq++
	d.ID = fmt.Sprintf("DLV-%d", s.deliverySeq)
	s.deliveries = append([]*Delivery{&d}, s.deliveries...)
	if len(s.deliveries) > 50 {
		s.deliveries = s.deliveries[:50]
	}
	return &d
}

func (s *Store) finishDelivery(deliveryID string, send func() error) {
	err := send()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.deliveries {
		if d.ID == deliveryID {
			d.Status, d.Detail = deliveryResult(err)
		}
	}
	s.dirty = true
}

func deliveryResult(err error) (string, string) {
	if err != nil {
		return "Gagal", err.Error()
	}
	return "Terkirim", ""
}

// ---------- Telegram Bot API ----------

func telegramCall(token, method string, payload any, out any) error {
	var body bytes.Buffer
	if payload != nil {
		_ = json.NewEncoder(&body).Encode(payload)
	}
	res, err := tgClient.Post("https://api.telegram.org/bot"+token+"/"+method, "application/json", &body)
	if err != nil {
		return fmt.Errorf("tidak dapat menghubungi server Telegram")
	}
	defer res.Body.Close()
	var resp struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	_ = json.NewDecoder(res.Body).Decode(&resp)
	if !resp.OK {
		switch {
		case res.StatusCode == http.StatusUnauthorized:
			return fmt.Errorf("token bot tidak valid")
		case strings.Contains(resp.Description, "chat not found"):
			return fmt.Errorf("chat tidak ditemukan: penerima harus memulai chat dengan bot terlebih dahulu")
		}
		return fmt.Errorf("Telegram menolak permintaan: %s", resp.Description)
	}
	if out != nil {
		_ = json.Unmarshal(resp.Result, out)
	}
	return nil
}

func sendTelegram(token, chatID, text string) error {
	return telegramCall(token, "sendMessage", map[string]string{"chat_id": chatID, "text": text}, nil)
}

// ---------- Handler ----------

func (api *API) notificationConfig(w http.ResponseWriter, r *http.Request) {
	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	writeJSON(w, 200, map[string]any{
		"channels": api.s.channels, "recipients": api.s.recipients, "deliveries": api.s.deliveries,
	})
}

// updateChannel: aktif/nonaktif dan konfigurasi kanal. Field yang tidak dikirim tidak diubah;
// token / password kosong berarti "tetap pakai yang lama".
func (api *API) updateChannel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled     *bool   `json:"enabled"`
		BotToken    *string `json:"botToken"`
		RemoveToken bool    `json:"removeToken"`
		Host        *string `json:"host"`
		Port        *int    `json:"port"`
		Security    *string `json:"security"`
		Username    *string `json:"username"`
		Password    *string `json:"password"`
		From        *string `json:"from"`
		FromName    *string `json:"fromName"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	s := api.s
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := s.channelByID(r.PathValue("id"))
	if ch == nil {
		writeErr(w, 404, "Kanal tidak ditemukan.")
		return
	}
	if body.Enabled != nil {
		ch.Enabled = *body.Enabled
	}

	switch ch.ID {
	case "telegram":
		if body.RemoveToken {
			s.tg = TelegramConfig{}
		} else if body.BotToken != nil && strings.TrimSpace(*body.BotToken) != "" {
			t := strings.TrimSpace(*body.BotToken)
			if !reBotToken.MatchString(t) {
				writeErr(w, 400, "Format token bot tidak valid. Contoh: 123456789:AAH... (dari @BotFather).")
				return
			}
			if t != s.tg.Token {
				s.tg = TelegramConfig{Token: t}
				ch.Verified = false
			}
		}
	case "email":
		next := s.smtp
		set := func(dst *string, v *string) {
			if v != nil {
				*dst = strings.TrimSpace(*v)
			}
		}
		set(&next.Host, body.Host)
		set(&next.Security, body.Security)
		set(&next.Username, body.Username)
		set(&next.From, body.From)
		set(&next.FromName, body.FromName)
		if body.Port != nil {
			next.Port = *body.Port
		}
		if body.Password != nil && *body.Password != "" {
			next.Password = *body.Password
		}
		if msg := validateSMTP(next); msg != "" {
			writeErr(w, 400, msg)
			return
		}
		if next != s.smtp {
			s.smtp = next
			ch.Verified = false
		}
	}
	s.refreshChannels()
	s.audit(currentUser(r), r, "Ubah kanal notifikasi", ch.Name, "Berhasil")
	writeJSON(w, 200, ch)
}

func validateSMTP(c SMTPConfig) string {
	if c.Host == "" && c.From == "" {
		return "" // boleh dikosongkan: kanal kembali ke mode simulasi
	}
	if !reHost.MatchString(c.Host) {
		return "Host SMTP tidak valid, contoh: smtp.gmail.com"
	}
	if c.Port < 1 || c.Port > 65535 {
		return "Port SMTP harus 1–65535 (umumnya 587 untuk STARTTLS atau 465 untuk SSL)."
	}
	if !slices.Contains([]string{"starttls", "ssl", "none"}, c.Security) {
		return "Keamanan koneksi harus STARTTLS, SSL/TLS, atau tanpa enkripsi."
	}
	if addr, err := mail.ParseAddress(c.From); err != nil || addr.Address != c.From {
		return "Alamat pengirim tidak valid."
	}
	if strings.ContainsAny(c.FromName, "\r\n<>\"") || len(c.FromName) > 64 {
		return "Nama pengirim tidak boleh berisi baris baru atau karakter < > \"."
	}
	if c.Security == "none" && c.Username != "" {
		return "Login SMTP memerlukan koneksi terenkripsi. Pilih STARTTLS atau SSL/TLS."
	}
	return ""
}

// testChannel: Telegram memeriksa token (getMe); Email mengirim email uji ke alamat "to".
func (api *API) testChannel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		To string `json:"to"`
	}
	_ = readJSON(r, &body) // body opsional untuk Telegram
	s := api.s
	id := r.PathValue("id")

	s.mu.RLock()
	tg, smtpCfg := s.tg, s.smtp
	s.mu.RUnlock()

	var err error
	msg := ""
	switch id {
	case "telegram":
		if tg.Token == "" {
			writeErr(w, 400, "Isi dan simpan token bot terlebih dahulu.")
			return
		}
		var me struct {
			Username string `json:"username"`
		}
		if err = telegramCall(tg.Token, "getMe", nil, &me); err == nil {
			s.mu.Lock()
			if s.tg.Token == tg.Token {
				s.tg.BotName = me.Username
			}
			s.mu.Unlock()
			msg = "Token valid. Bot terhubung sebagai @" + me.Username + "."
		}
	case "email":
		if !smtpCfg.ready() {
			writeErr(w, 400, "Isi dan simpan konfigurasi SMTP terlebih dahulu.")
			return
		}
		to := strings.TrimSpace(body.To)
		if addr, e := mail.ParseAddress(to); e != nil || addr.Address != to {
			writeErr(w, 400, "Alamat email tujuan uji tidak valid.")
			return
		}
		err = sendEmail(smtpCfg, to, "[SiberSentri] Email uji",
			"Konfigurasi SMTP SiberSentri berhasil. Notifikasi alert akan dikirim dari alamat ini.")
		msg = "Email uji terkirim ke " + to + "."
	default:
		writeErr(w, 404, "Kanal tidak ditemukan.")
		return
	}

	s.mu.Lock()
	ch := s.channelByID(id)
	ch.Verified = err == nil
	s.refreshChannels()
	view := *ch
	s.mu.Unlock()
	if err != nil {
		writeErr(w, 502, "Uji koneksi gagal: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"message": msg, "channel": view})
}

// validateRecipient merapikan dan memeriksa input penerima.
func validateRecipient(rc *Recipient) string {
	rc.Name, rc.Target = strings.TrimSpace(rc.Name), strings.TrimSpace(rc.Target)
	if rc.Name == "" {
		return "Nama penerima wajib diisi."
	}
	switch rc.Channel {
	case "telegram":
		if rePhone.MatchString(rc.Target) {
			return "Bot Telegram tidak dapat mengirim ke nomor HP. Gunakan Chat ID penerima (contoh 123456789) atau @username channel/grup."
		}
		if !reTelegramTarget.MatchString(rc.Target) {
			return "Isi Chat ID Telegram (angka, contoh 123456789) atau @username channel/grup."
		}
	case "email":
		if addr, err := mail.ParseAddress(rc.Target); err != nil || addr.Address != rc.Target {
			return "Alamat email tidak valid."
		}
	default:
		return "Kanal harus Telegram atau Email."
	}
	if _, ok := sevRank[rc.MinSeverity]; !ok {
		return "Tingkat bahaya minimum tidak valid."
	}
	for _, t := range rc.Types {
		if !slices.Contains(threatTypes, t) {
			return "Jenis serangan tidak dikenal: " + t
		}
	}
	if rc.Types == nil {
		rc.Types = []string{}
	}
	return ""
}

func (api *API) createRecipient(w http.ResponseWriter, r *http.Request) {
	var rc Recipient
	if err := readJSON(r, &rc); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	if msg := validateRecipient(&rc); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	api.s.mu.Lock()
	defer api.s.mu.Unlock()
	api.s.recipientSeq++
	rc.ID = fmt.Sprintf("rcp-%d", api.s.recipientSeq)
	api.s.recipients = append(api.s.recipients, &rc)
	api.s.audit(currentUser(r), r, "Tambah penerima notifikasi", rc.Name+" ("+rc.Channel+")", "Berhasil")
	writeJSON(w, 201, rc)
}

func (api *API) recipientByID(id string) *Recipient {
	for _, rc := range api.s.recipients {
		if rc.ID == id {
			return rc
		}
	}
	return nil
}

func (api *API) updateRecipient(w http.ResponseWriter, r *http.Request) {
	api.s.mu.Lock()
	defer api.s.mu.Unlock()
	rc := api.recipientByID(r.PathValue("id"))
	if rc == nil {
		writeErr(w, 404, "Penerima tidak ditemukan.")
		return
	}
	next := *rc // ubah salinan dulu, simpan hanya jika valid
	if err := readJSON(r, &next); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	next.ID = rc.ID
	if msg := validateRecipient(&next); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	*rc = next
	api.s.audit(currentUser(r), r, "Ubah penerima notifikasi", rc.Name+" ("+rc.Channel+")", "Berhasil")
	writeJSON(w, 200, rc)
}

func (api *API) deleteRecipient(w http.ResponseWriter, r *http.Request) {
	api.s.mu.Lock()
	defer api.s.mu.Unlock()
	id := r.PathValue("id")
	i := slices.IndexFunc(api.s.recipients, func(rc *Recipient) bool { return rc.ID == id })
	if i < 0 {
		writeErr(w, 404, "Penerima tidak ditemukan.")
		return
	}
	api.s.audit(currentUser(r), r, "Hapus penerima notifikasi", api.s.recipients[i].Name, "Berhasil")
	api.s.recipients = slices.Delete(api.s.recipients, i, i+1)
	w.WriteHeader(http.StatusNoContent)
}

// testRecipient mengirim pesan uji ke satu penerima. Jika kanal sudah dikonfigurasi,
// hasilnya ditunggu agar pengguna langsung tahu apakah tujuan benar.
func (api *API) testRecipient(w http.ResponseWriter, r *http.Request) {
	s := api.s
	s.mu.RLock()
	rc := api.recipientByID(r.PathValue("id"))
	var target, channel, name string
	var enabled, live bool
	tg, smtpCfg := s.tg, s.smtp
	if rc != nil {
		target, channel, name = rc.Target, rc.Channel, rc.Name
		if ch := s.channelByID(channel); ch != nil {
			enabled, live = ch.Enabled, ch.Live
		}
	}
	s.mu.RUnlock()
	if rc == nil {
		writeErr(w, 404, "Penerima tidak ditemukan.")
		return
	}
	if !enabled {
		writeErr(w, 400, fmt.Sprintf("Kanal %s sedang nonaktif. Aktifkan kanal terlebih dahulu.", channel))
		return
	}

	d := Delivery{Time: time.Now().Format("15:04"), Title: "Pesan uji", Recipient: name, Channel: channel, Target: target, Status: "Disimulasikan"}
	if live {
		const text = "[SiberSentri] Pesan uji. Notifikasi alert akan dikirim ke tujuan ini."
		if channel == "telegram" {
			d.Status, d.Detail = deliveryResult(sendTelegram(tg.Token, target, text))
		} else {
			d.Status, d.Detail = deliveryResult(sendEmail(smtpCfg, target, "[SiberSentri] Pesan uji", text))
		}
	}
	s.mu.Lock()
	saved := *s.addDelivery(d)
	s.mu.Unlock()
	writeJSON(w, 200, saved)
}
