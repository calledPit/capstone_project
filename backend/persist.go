package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

// BE-04: penyimpanan data.
//
// Seluruh data (akun, aplikasi, alert, log event, konfigurasi notifikasi, audit trail, hasil
// evaluasi model) disimpan ke satu file database JSON: data/sibersentri-db.json.
// Penulisan atomik (tulis file sementara lalu rename) agar file tidak rusak bila server mati
// di tengah penulisan. Rahasia kanal notifikasi dienkripsi (security.go), password dan
// API key hanya disimpan sebagai hash.

const dbVersion = 1

type dbUser struct {
	User
	PasswordHash string `json:"passwordHash"`
}

type dbApp struct {
	Application
	APIKeyHash string `json:"apiKeyHash"`
}

type dbNotification struct {
	Notification
	CreatedAt time.Time `json:"createdAt"`
}

type dbSnapshot struct {
	Version  int              `json:"version"`
	SavedAt  time.Time        `json:"savedAt"`
	Users    []dbUser         `json:"users"`
	Sessions []Session        `json:"sessions"`
	Apps     []dbApp          `json:"applications"`
	Alerts   []*Alert         `json:"alerts"`
	Events   []EventRecord    `json:"events"`
	Notifs   []dbNotification `json:"notifications"`
	Exports  []ExportEntry    `json:"exports"`
	Audit    []AuditEntry     `json:"auditLog"`
	Traffic  []int            `json:"traffic"`
	Anomaly  []int            `json:"anomaly"`
	Classes  map[string]int   `json:"classBase"`
	High24h  int              `json:"high24h"`

	Channels   []*Channel   `json:"channels"`
	Recipients []*Recipient `json:"recipients"`
	Deliveries []*Delivery  `json:"deliveries"`
	Telegram   struct {
		Token   string `json:"token"` // terenkripsi
		BotName string `json:"botName"`
	} `json:"telegram"`
	SMTP SMTPConfig `json:"smtp"` // Password terenkripsi

	Evaluation *Evaluation `json:"evaluation,omitempty"`
	LLM        *LLMConfig  `json:"llm,omitempty"`

	Seq struct {
		Alert, Recipient, Delivery, Audit, User, Event int
	} `json:"seq"`
}

func (s *Store) snapshot() dbSnapshot {
	snap := dbSnapshot{Version: dbVersion, SavedAt: time.Now(), Alerts: s.alerts, Events: s.events, Exports: s.exports,
		Audit: s.auditLog, Traffic: s.traffic, Anomaly: s.anomaly, Classes: s.classBase, High24h: s.high24h,
		Channels: s.channels, Recipients: s.recipients, Deliveries: s.deliveries, Evaluation: s.evaluation, LLM: &s.llm}
	for _, u := range s.users {
		snap.Users = append(snap.Users, dbUser{*u, u.PasswordHash})
	}
	for _, ss := range s.sessions {
		snap.Sessions = append(snap.Sessions, *ss)
	}
	for _, a := range s.apps {
		snap.Apps = append(snap.Apps, dbApp{*a, a.APIKeyHash})
	}
	for _, n := range s.notifications {
		snap.Notifs = append(snap.Notifs, dbNotification{*n, n.CreatedAt})
	}
	snap.Telegram.Token, snap.Telegram.BotName = s.box.seal(s.tg.Token), s.tg.BotName
	snap.SMTP = s.smtp
	snap.SMTP.Password = s.box.seal(s.smtp.Password)
	snap.Seq.Alert, snap.Seq.Recipient, snap.Seq.Delivery = s.alertSeq, s.recipientSeq, s.deliverySeq
	snap.Seq.Audit, snap.Seq.User, snap.Seq.Event = s.auditSeq, s.userSeq, s.eventSeq
	return snap
}

func (s *Store) restore(snap dbSnapshot) error {
	tok, err := s.box.open(snap.Telegram.Token)
	if err != nil {
		return fmt.Errorf("token Telegram: %w", err)
	}
	pw, err := s.box.open(snap.SMTP.Password)
	if err != nil {
		return fmt.Errorf("password SMTP: %w", err)
	}
	s.users = nil
	for _, u := range snap.Users {
		x := u.User
		x.PasswordHash = u.PasswordHash
		s.users = append(s.users, &x)
	}
	s.sessions = map[string]*Session{}
	for _, ss := range snap.Sessions {
		if time.Now().Before(ss.Expires) {
			c := ss
			s.sessions[c.Token] = &c
		}
	}
	s.apps = nil
	for _, a := range snap.Apps {
		x := a.Application
		x.APIKeyHash = a.APIKeyHash
		s.apps = append(s.apps, &x)
	}
	s.notifications = nil
	for _, n := range snap.Notifs {
		x := n.Notification
		x.CreatedAt = n.CreatedAt
		s.notifications = append(s.notifications, &x)
	}
	s.alerts, s.events, s.exports, s.auditLog = snap.Alerts, snap.Events, snap.Exports, snap.Audit
	if len(snap.Traffic) == 24 && len(snap.Anomaly) == 24 {
		s.traffic, s.anomaly = snap.Traffic, snap.Anomaly
	}
	if snap.Classes != nil {
		s.classBase = snap.Classes
	}
	s.high24h = snap.High24h
	if len(snap.Channels) > 0 {
		s.channels = snap.Channels
	}
	s.recipients, s.deliveries = snap.Recipients, snap.Deliveries
	s.tg = TelegramConfig{Token: tok, BotName: snap.Telegram.BotName}
	s.smtp = snap.SMTP
	s.smtp.Password = pw
	s.evaluation = snap.Evaluation
	if snap.LLM != nil {
		s.llm = *snap.LLM
	}
	s.alertSeq, s.recipientSeq, s.deliverySeq = snap.Seq.Alert, snap.Seq.Recipient, snap.Seq.Delivery
	s.auditSeq, s.userSeq, s.eventSeq = snap.Seq.Audit, snap.Seq.User, snap.Seq.Event
	for _, r := range s.recipients {
		if r.Types == nil {
			r.Types = []string{}
		}
	}
	s.refreshChannels()
	return nil
}

func (s *Store) dbPath() string { return filepath.Join(s.dataDir, "sibersentri-db.json") }

// load memuat file database. false = file belum ada (pakai data awal).
func (s *Store) load() (bool, error) {
	b, err := os.ReadFile(s.dbPath())
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var snap dbSnapshot
	if err := json.Unmarshal(b, &snap); err != nil {
		return false, fmt.Errorf("file database rusak: %w", err)
	}
	return true, s.restore(snap)
}

// save menulis snapshot secara atomik. Pemanggil memegang s.mu (minimal RLock).
func (s *Store) save() error {
	b, err := json.MarshalIndent(s.snapshot(), "", "  ")
	if err != nil {
		return err
	}
	tmp := s.dbPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.dbPath())
}

// autosave menyimpan ke file paling lambat 1 detik setelah ada perubahan.
func (s *Store) autosave() {
	for range time.Tick(time.Second) {
		s.mu.Lock()
		if s.dirty {
			if err := s.save(); err != nil {
				log.Printf("gagal menyimpan database: %v", err)
			} else {
				s.dirty = false
			}
		}
		s.mu.Unlock()
	}
}

func (s *Store) markDirty() {
	s.mu.Lock()
	s.dirty = true
	s.mu.Unlock()
}
