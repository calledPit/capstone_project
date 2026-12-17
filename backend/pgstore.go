package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BE-04: penyimpanan PostgreSQL.
//
// Data dinormalisasi ke tabel-tabel di schema.sql: users, sessions, applications, alerts
// (+ alert_log_lines, alert_guide_steps), events, notifications, exports, audit_log,
// notification_channels, notification_recipients (+ recipient_attack_types),
// notification_deliveries, dan settings.
//
// Setiap penyimpanan menulis ulang isi tabel dalam SATU transaksi (DELETE lalu COPY), jadi
// database selalu konsisten: bila gagal di tengah, transaksi dibatalkan dan data lama utuh.

//go:embed schema.sql
var schemaSQL string

type pgStorage struct {
	pool *pgxpool.Pool
	desc string
}

func openPostgres(dsn string) (*pgStorage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("konfigurasi PostgreSQL tidak valid: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("tidak bisa terhubung ke PostgreSQL: %w", err)
	}
	if _, err := pool.Exec(ctx, schemaSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("gagal membuat skema database: %w", err)
	}
	return &pgStorage{pool: pool, desc: describeDSN(dsn)}, nil
}

// describeDSN menampilkan host/database tanpa password untuk log.
func describeDSN(dsn string) string {
	if u, err := url.Parse(dsn); err == nil && u.Host != "" {
		return "PostgreSQL " + u.Host + u.Path
	}
	return "PostgreSQL"
}

func (p *pgStorage) name() string { return p.desc }

// ---------- Tulis ----------

type pgTable struct {
	name string
	cols []string
	rows [][]any
}

// Urutan penting: tabel induk sebelum tabel anak (foreign key).
func (p *pgStorage) prepare(snap dbSnapshot) (func() error, error) {
	t := map[string]*pgTable{}
	add := func(name string, cols ...string) *pgTable {
		t[name] = &pgTable{name: name, cols: cols}
		return t[name]
	}
	users := add("users", "id", "name", "role", "email", "active", "created_at", "last_login", "password_hash", "pos")
	sessions := add("sessions", "token_hash", "user_email", "expires_at")
	apps := add("applications", "id", "name", "description", "method", "connected", "last_event", "events_today", "endpoint", "db_host", "db_table", "api_key_hash", "key_preview", "created_at", "pos")
	alerts := add("alerts", "id", "app_id", "app_name", "attack_type", "source_ip", "severity", "status", "endpoint", "requests", "confidence", "risk_score", "engine", "reason", "note", "time_label", "date_label", "created_at", "pos")
	logLines := add("alert_log_lines", "alert_id", "seq", "t", "text", "danger", "muted")
	guide := add("alert_guide_steps", "alert_id", "seq", "title", "description", "checked")
	events := add("events", "id", "time_label", "app_id", "app_name", "event", "ip", "method", "path", "payload", "username", "response", "label", "alert_id", "engine", "pos")
	notifs := add("notifications", "pos", "alert_id", "title", "app_name", "severity", "is_read", "created_at")
	exports := add("exports", "file", "kind", "period", "app_name", "format", "created", "pos")
	audit := add("audit_log", "id", "time_label", "username", "role", "action", "target", "ip", "result", "pos")
	channels := add("notification_channels", "id", "name", "enabled", "live", "verified", "status", "config", "pos")
	recips := add("notification_recipients", "id", "name", "channel", "target", "min_severity", "active", "pos")
	recipTypes := add("recipient_attack_types", "recipient_id", "attack_type")
	deliveries := add("notification_deliveries", "id", "time_label", "alert_id", "title", "recipient", "channel", "target", "status", "detail", "pos")
	settings := add("settings", "key", "value")

	emails := map[string]bool{}
	for i, u := range snap.Users {
		emails[u.Email] = true
		users.rows = append(users.rows, []any{u.ID, u.Name, u.Role, u.Email, u.Active, u.CreatedAt, u.LastLogin, u.PasswordHash, i})
	}
	for _, s := range snap.Sessions {
		if emails[s.Email] && time.Now().Before(s.Expires) {
			sessions.rows = append(sessions.rows, []any{s.Token, s.Email, s.Expires})
		}
	}
	for i, a := range snap.Apps {
		apps.rows = append(apps.rows, []any{a.ID, a.Name, a.Desc, a.Method, a.Connected, a.LastEvent, a.EventsToday, a.Endpoint, a.DBHost, a.DBTable, a.APIKeyHash, a.KeyPreview, a.CreatedAt, i})
	}
	for i, a := range snap.Alerts {
		alerts.rows = append(alerts.rows, []any{a.ID, a.AppID, a.App, a.Type, a.IP, a.Severity, a.Status, a.Endpoint, a.Requests, a.Confidence, a.RiskScore, a.Engine, a.Reason, a.Note, a.Time, a.Date, a.CreatedAt, i})
		for j, l := range a.Log {
			logLines.rows = append(logLines.rows, []any{a.ID, j, l.T, l.Text, l.Danger, l.Muted})
		}
		for j, g := range a.Guide {
			checked := j < len(a.Checked) && a.Checked[j]
			guide.rows = append(guide.rows, []any{a.ID, j, g.Title, g.Desc, checked})
		}
	}
	for i, e := range snap.Events {
		events.rows = append(events.rows, []any{e.ID, e.Time, e.AppID, e.App, e.Event, e.IP, e.Method, e.Path, e.Payload, e.User, e.Response, e.Label, e.AlertID, e.Engine, i})
	}
	for i, n := range snap.Notifs {
		notifs.rows = append(notifs.rows, []any{i, n.AlertID, n.Title, n.App, n.Severity, n.Read, n.CreatedAt})
	}
	for i, x := range snap.Exports {
		exports.rows = append(exports.rows, []any{x.File, x.Kind, x.Period, x.App, x.Format, x.Created, i})
	}
	for i, a := range snap.Audit {
		audit.rows = append(audit.rows, []any{a.ID, a.Time, a.User, a.Role, a.Action, a.Target, a.IP, a.Result, i})
	}
	for i, c := range snap.Channels {
		cfg, err := json.Marshal(c.Config)
		if err != nil {
			return nil, err
		}
		channels.rows = append(channels.rows, []any{c.ID, c.Name, c.Enabled, c.Live, c.Verified, c.Status, string(cfg), i})
	}
	for i, r := range snap.Recipients {
		recips.rows = append(recips.rows, []any{r.ID, r.Name, r.Channel, r.Target, r.MinSeverity, r.Active, i})
		seen := map[string]bool{}
		for _, typ := range r.Types {
			if !seen[typ] {
				seen[typ] = true
				recipTypes.rows = append(recipTypes.rows, []any{r.ID, typ})
			}
		}
	}
	for i, d := range snap.Deliveries {
		deliveries.rows = append(deliveries.rows, []any{d.ID, d.Time, d.AlertID, d.Title, d.Recipient, d.Channel, d.Target, d.Status, d.Detail, i})
	}
	stats := map[string]any{"traffic": snap.Traffic, "anomaly": snap.Anomaly, "classBase": snap.Classes, "high24h": snap.High24h}
	for key, v := range map[string]any{"telegram": snap.Telegram, "smtp": snap.SMTP, "llm": snap.LLM, "evaluation": snap.Evaluation, "stats": stats, "sequences": snap.Seq} {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		settings.rows = append(settings.rows, []any{key, string(b)})
	}

	order := []*pgTable{users, sessions, apps, alerts, logLines, guide, events, notifs, exports, audit, channels, recips, recipTypes, deliveries, settings}
	return func() error { return p.write(order) }, nil
}

func (p *pgStorage) write(order []*pgTable) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // tidak berpengaruh setelah Commit

	// Hapus dari tabel anak ke induk, lalu isi dari induk ke anak.
	for i := len(order) - 1; i >= 0; i-- {
		if _, err := tx.Exec(ctx, "DELETE FROM "+pgx.Identifier{order[i].name}.Sanitize()); err != nil {
			return fmt.Errorf("hapus %s: %w", order[i].name, err)
		}
	}
	for _, tb := range order {
		if len(tb.rows) == 0 {
			continue
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{tb.name}, tb.cols, pgx.CopyFromRows(tb.rows)); err != nil {
			return fmt.Errorf("tulis %s: %w", tb.name, err)
		}
	}
	return tx.Commit(ctx)
}

// ---------- Baca ----------

func (p *pgStorage) load() (*dbSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var n int
	if err := p.pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil // database masih kosong
	}
	snap := &dbSnapshot{Version: dbVersion}

	q := func(sql string, scan func(pgx.Rows) error) error {
		rows, err := p.pool.Query(ctx, sql)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}

	err := q(`SELECT id, name, role, email, active, created_at, last_login, password_hash FROM users ORDER BY pos`, func(r pgx.Rows) error {
		var u dbUser
		err := r.Scan(&u.ID, &u.Name, &u.Role, &u.Email, &u.Active, &u.CreatedAt, &u.LastLogin, &u.PasswordHash)
		snap.Users = append(snap.Users, u)
		return err
	})
	if err == nil {
		err = q(`SELECT token_hash, user_email, expires_at FROM sessions`, func(r pgx.Rows) error {
			var s Session
			err := r.Scan(&s.Token, &s.Email, &s.Expires)
			snap.Sessions = append(snap.Sessions, s)
			return err
		})
	}
	if err == nil {
		err = q(`SELECT id, name, description, method, connected, last_event, events_today, endpoint, db_host, db_table, api_key_hash, key_preview, created_at
			FROM applications ORDER BY pos`, func(r pgx.Rows) error {
			var a dbApp
			err := r.Scan(&a.ID, &a.Name, &a.Desc, &a.Method, &a.Connected, &a.LastEvent, &a.EventsToday, &a.Endpoint, &a.DBHost, &a.DBTable, &a.APIKeyHash, &a.KeyPreview, &a.CreatedAt)
			snap.Apps = append(snap.Apps, a)
			return err
		})
	}
	byID := map[string]*Alert{}
	if err == nil {
		err = q(`SELECT id, app_id, app_name, attack_type, source_ip, severity, status, endpoint, requests, confidence, risk_score, engine, reason, note, time_label, date_label, created_at
			FROM alerts ORDER BY pos`, func(r pgx.Rows) error {
			a := &Alert{Log: []LogLine{}, Guide: []GuideStep{}, Checked: []bool{}}
			err := r.Scan(&a.ID, &a.AppID, &a.App, &a.Type, &a.IP, &a.Severity, &a.Status, &a.Endpoint, &a.Requests, &a.Confidence, &a.RiskScore, &a.Engine, &a.Reason, &a.Note, &a.Time, &a.Date, &a.CreatedAt)
			snap.Alerts = append(snap.Alerts, a)
			byID[a.ID] = a
			return err
		})
	}
	if err == nil {
		err = q(`SELECT alert_id, t, text, danger, muted FROM alert_log_lines ORDER BY alert_id, seq`, func(r pgx.Rows) error {
			var id string
			var l LogLine
			if err := r.Scan(&id, &l.T, &l.Text, &l.Danger, &l.Muted); err != nil {
				return err
			}
			if a := byID[id]; a != nil {
				a.Log = append(a.Log, l)
			}
			return nil
		})
	}
	if err == nil {
		err = q(`SELECT alert_id, title, description, checked FROM alert_guide_steps ORDER BY alert_id, seq`, func(r pgx.Rows) error {
			var id string
			var g GuideStep
			var checked bool
			if err := r.Scan(&id, &g.Title, &g.Desc, &checked); err != nil {
				return err
			}
			if a := byID[id]; a != nil {
				a.Guide = append(a.Guide, g)
				a.Checked = append(a.Checked, checked)
			}
			return nil
		})
	}
	if err == nil {
		err = q(`SELECT id, time_label, app_id, app_name, event, ip, method, path, payload, username, response, label, alert_id, engine FROM events ORDER BY pos`, func(r pgx.Rows) error {
			var e EventRecord
			err := r.Scan(&e.ID, &e.Time, &e.AppID, &e.App, &e.Event, &e.IP, &e.Method, &e.Path, &e.Payload, &e.User, &e.Response, &e.Label, &e.AlertID, &e.Engine)
			snap.Events = append(snap.Events, e)
			return err
		})
	}
	if err == nil {
		err = q(`SELECT alert_id, title, app_name, severity, is_read, created_at FROM notifications ORDER BY pos`, func(r pgx.Rows) error {
			var n dbNotification
			err := r.Scan(&n.AlertID, &n.Title, &n.App, &n.Severity, &n.Read, &n.CreatedAt)
			snap.Notifs = append(snap.Notifs, n)
			return err
		})
	}
	if err == nil {
		err = q(`SELECT file, kind, period, app_name, format, created FROM exports ORDER BY pos`, func(r pgx.Rows) error {
			var x ExportEntry
			err := r.Scan(&x.File, &x.Kind, &x.Period, &x.App, &x.Format, &x.Created)
			snap.Exports = append(snap.Exports, x)
			return err
		})
	}
	if err == nil {
		err = q(`SELECT id, time_label, username, role, action, target, ip, result FROM audit_log ORDER BY pos`, func(r pgx.Rows) error {
			var a AuditEntry
			err := r.Scan(&a.ID, &a.Time, &a.User, &a.Role, &a.Action, &a.Target, &a.IP, &a.Result)
			snap.Audit = append(snap.Audit, a)
			return err
		})
	}
	if err == nil {
		err = q(`SELECT id, name, enabled, live, verified, status, config FROM notification_channels ORDER BY pos`, func(r pgx.Rows) error {
			c := &Channel{}
			var cfg []byte
			if err := r.Scan(&c.ID, &c.Name, &c.Enabled, &c.Live, &c.Verified, &c.Status, &cfg); err != nil {
				return err
			}
			snap.Channels = append(snap.Channels, c)
			return json.Unmarshal(cfg, &c.Config)
		})
	}
	recipByID := map[string]*Recipient{}
	if err == nil {
		err = q(`SELECT id, name, channel, target, min_severity, active FROM notification_recipients ORDER BY pos`, func(r pgx.Rows) error {
			x := &Recipient{Types: []string{}}
			err := r.Scan(&x.ID, &x.Name, &x.Channel, &x.Target, &x.MinSeverity, &x.Active)
			snap.Recipients = append(snap.Recipients, x)
			recipByID[x.ID] = x
			return err
		})
	}
	if err == nil {
		err = q(`SELECT recipient_id, attack_type FROM recipient_attack_types ORDER BY recipient_id, attack_type`, func(r pgx.Rows) error {
			var id, typ string
			if err := r.Scan(&id, &typ); err != nil {
				return err
			}
			if x := recipByID[id]; x != nil {
				x.Types = append(x.Types, typ)
			}
			return nil
		})
	}
	if err == nil {
		err = q(`SELECT id, time_label, alert_id, title, recipient, channel, target, status, detail FROM notification_deliveries ORDER BY pos`, func(r pgx.Rows) error {
			d := &Delivery{}
			err := r.Scan(&d.ID, &d.Time, &d.AlertID, &d.Title, &d.Recipient, &d.Channel, &d.Target, &d.Status, &d.Detail)
			snap.Deliveries = append(snap.Deliveries, d)
			return err
		})
	}
	if err == nil {
		err = q(`SELECT key, value FROM settings`, func(r pgx.Rows) error {
			var key string
			var v []byte
			if err := r.Scan(&key, &v); err != nil {
				return err
			}
			switch key {
			case "telegram":
				return json.Unmarshal(v, &snap.Telegram)
			case "smtp":
				return json.Unmarshal(v, &snap.SMTP)
			case "llm":
				return json.Unmarshal(v, &snap.LLM)
			case "evaluation":
				return json.Unmarshal(v, &snap.Evaluation)
			case "sequences":
				return json.Unmarshal(v, &snap.Seq)
			case "stats":
				var st struct {
					Traffic   []int          `json:"traffic"`
					Anomaly   []int          `json:"anomaly"`
					ClassBase map[string]int `json:"classBase"`
					High24h   int            `json:"high24h"`
				}
				if err := json.Unmarshal(v, &st); err != nil {
					return err
				}
				snap.Traffic, snap.Anomaly, snap.Classes, snap.High24h = st.Traffic, st.Anomaly, st.ClassBase, st.High24h
			}
			return nil
		})
	}
	if err != nil {
		return nil, fmt.Errorf("gagal membaca PostgreSQL: %w", err)
	}
	return snap, nil
}
