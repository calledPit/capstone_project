-- Skema database PostgreSQL SiberSentri (BE-04).
-- Dijalankan otomatis oleh backend saat start (CREATE ... IF NOT EXISTS), aman dijalankan ulang.
-- Kolom "pos" menyimpan urutan tampil daftar di aplikasi.

-- ---------- Akun dan sesi (BE-01) ----------
CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('Admin', 'Analis')),
    email         TEXT NOT NULL UNIQUE,
    active        BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TEXT NOT NULL,
    last_login    TEXT NOT NULL DEFAULT '-',
    password_hash TEXT NOT NULL,            -- PBKDF2-SHA256, bukan password asli
    pos           INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT PRIMARY KEY,            -- SHA-256 dari token; token asli tidak disimpan
    user_email TEXT NOT NULL REFERENCES users (email) ON UPDATE CASCADE ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL
);

-- ---------- Aplikasi yang dipantau (BE-02) ----------
CREATE TABLE IF NOT EXISTS applications (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    method       TEXT NOT NULL CHECK (method IN ('webhook', 'worker')),
    connected    BOOLEAN NOT NULL DEFAULT FALSE,
    last_event   TEXT NOT NULL DEFAULT '',
    events_today INTEGER NOT NULL DEFAULT 0,
    endpoint     TEXT NOT NULL DEFAULT '',
    db_host      TEXT NOT NULL DEFAULT '',
    db_table     TEXT NOT NULL DEFAULT '',
    api_key_hash TEXT NOT NULL,             -- SHA-256 dari API key
    key_preview  TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    pos          INTEGER NOT NULL
);

-- ---------- Alert / insiden (BE-06, LLM-03) ----------
CREATE TABLE IF NOT EXISTS alerts (
    id          TEXT PRIMARY KEY,
    app_id      TEXT NOT NULL,              -- tanpa FK: alert tetap tersimpan walau aplikasi dihapus
    app_name    TEXT NOT NULL,
    attack_type TEXT NOT NULL,
    source_ip   TEXT NOT NULL,
    severity    TEXT NOT NULL CHECK (severity IN ('Kritis', 'Tinggi', 'Sedang', 'Rendah')),
    status      TEXT NOT NULL CHECK (status IN ('Baru', 'Ditangani', 'Diabaikan')),
    endpoint    TEXT NOT NULL,
    requests    TEXT NOT NULL,
    confidence  TEXT NOT NULL,
    risk_score  INTEGER NOT NULL CHECK (risk_score BETWEEN 0 AND 100),
    engine      TEXT NOT NULL,
    reason      TEXT NOT NULL,
    note        TEXT NOT NULL DEFAULT '',
    time_label  TEXT NOT NULL,
    date_label  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    pos         INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS alerts_app_idx ON alerts (app_id);
CREATE INDEX IF NOT EXISTS alerts_status_idx ON alerts (status, severity);

CREATE TABLE IF NOT EXISTS alert_log_lines (
    alert_id TEXT NOT NULL REFERENCES alerts (id) ON DELETE CASCADE,
    seq      INTEGER NOT NULL,
    t        TEXT NOT NULL,
    text     TEXT NOT NULL,
    danger   BOOLEAN NOT NULL DEFAULT FALSE,
    muted    BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (alert_id, seq)
);

CREATE TABLE IF NOT EXISTS alert_guide_steps (
    alert_id    TEXT NOT NULL REFERENCES alerts (id) ON DELETE CASCADE,
    seq         INTEGER NOT NULL,
    title       TEXT NOT NULL,
    description TEXT NOT NULL,
    checked     BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (alert_id, seq)
);

-- ---------- Log event yang sudah dinormalisasi (BE-03, BE-04) ----------
CREATE TABLE IF NOT EXISTS events (
    id         INTEGER PRIMARY KEY,
    time_label TEXT NOT NULL,
    app_id     TEXT NOT NULL,
    app_name   TEXT NOT NULL,
    event      TEXT NOT NULL,
    ip         TEXT NOT NULL,
    method     TEXT NOT NULL,
    path       TEXT NOT NULL,
    payload    TEXT NOT NULL,
    username   TEXT NOT NULL,
    response   INTEGER NOT NULL,
    label      TEXT NOT NULL,               -- jenis serangan atau 'Normal'
    alert_id   TEXT NOT NULL DEFAULT '',
    engine     TEXT NOT NULL,
    pos        INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS events_app_idx ON events (app_id);
CREATE INDEX IF NOT EXISTS events_label_idx ON events (label);

-- ---------- Notifikasi di aplikasi dan riwayat ekspor ----------
CREATE TABLE IF NOT EXISTS notifications (
    pos        INTEGER PRIMARY KEY,
    alert_id   TEXT NOT NULL,
    title      TEXT NOT NULL,
    app_name   TEXT NOT NULL,
    severity   TEXT NOT NULL,
    is_read    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS exports (
    file     TEXT PRIMARY KEY,
    kind     TEXT NOT NULL,
    period   TEXT NOT NULL,
    app_name TEXT NOT NULL,
    format   TEXT NOT NULL,
    created  TEXT NOT NULL,
    pos      INTEGER NOT NULL
);

-- ---------- Audit trail (BE-08) ----------
CREATE TABLE IF NOT EXISTS audit_log (
    id         INTEGER PRIMARY KEY,
    time_label TEXT NOT NULL,
    username   TEXT NOT NULL,
    role       TEXT NOT NULL,
    action     TEXT NOT NULL,
    target     TEXT NOT NULL,
    ip         TEXT NOT NULL,
    result     TEXT NOT NULL,
    pos        INTEGER NOT NULL
);

-- ---------- Peringatan Telegram / email (BE-05, FE-07) ----------
CREATE TABLE IF NOT EXISTS notification_channels (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    enabled  BOOLEAN NOT NULL,
    live     BOOLEAN NOT NULL,
    verified BOOLEAN NOT NULL,
    status   TEXT NOT NULL,
    config   JSONB NOT NULL DEFAULT '{}',   -- tampilan konfigurasi, tanpa rahasia
    pos      INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS notification_recipients (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    channel      TEXT NOT NULL,
    target       TEXT NOT NULL,
    min_severity TEXT NOT NULL,
    active       BOOLEAN NOT NULL,
    pos          INTEGER NOT NULL
);

-- Jenis serangan yang dipantau penerima; kosong = semua jenis.
CREATE TABLE IF NOT EXISTS recipient_attack_types (
    recipient_id TEXT NOT NULL REFERENCES notification_recipients (id) ON DELETE CASCADE,
    attack_type  TEXT NOT NULL,
    PRIMARY KEY (recipient_id, attack_type)
);

CREATE TABLE IF NOT EXISTS notification_deliveries (
    id         TEXT PRIMARY KEY,
    time_label TEXT NOT NULL,
    alert_id   TEXT NOT NULL DEFAULT '',
    title      TEXT NOT NULL,
    recipient  TEXT NOT NULL,
    channel    TEXT NOT NULL,
    target     TEXT NOT NULL,
    status     TEXT NOT NULL,
    detail     TEXT NOT NULL DEFAULT '',
    pos        INTEGER NOT NULL
);

-- ---------- Pengaturan dan statistik ----------
-- telegram / smtp (rahasia terenkripsi AES-256-GCM), llm, evaluation, stats, sequences.
CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value JSONB NOT NULL
);
