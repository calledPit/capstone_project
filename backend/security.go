package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// BE-08: rate limiting, enkripsi, audit trail.
//
//   - Password akun disimpan sebagai hash PBKDF2-SHA256 (600.000 iterasi, salt acak per akun).
//   - API key aplikasi disimpan sebagai hash SHA-256; key asli hanya ditampilkan sekali.
//   - Rahasia kanal notifikasi (token bot Telegram, password SMTP) dienkripsi AES-256-GCM
//     sebelum ditulis ke file database. Kunci enkripsi dari env SIBERSENTRI_SECRET_KEY
//     (64 karakter hex) atau dibuat otomatis di data/secret.key.
//   - Rate limiting per IP untuk login, per aplikasi untuk ingest, dan per sesi untuk API.
//   - Audit trail mencatat aksi penting pengguna (login, ubah konfigurasi, tangani alert, dll.).

// ---------- Password ----------

const pbkdf2Iter = 600_000

func hashPassword(pw string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	key, _ := pbkdf2.Key(sha256.New, pw, salt, pbkdf2Iter, 32)
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pbkdf2Iter, hex.EncodeToString(salt), hex.EncodeToString(key))
}

func checkPassword(stored, pw string) bool {
	var iter int
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	if _, err := fmt.Sscan(parts[1], &iter); err != nil || iter < 1 {
		return false
	}
	salt, err1 := hex.DecodeString(parts[2])
	want, err2 := hex.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// Hash API key: cukup SHA-256 karena key acak 64 bit+ (bukan password buatan manusia).
func hashKey(k string) string {
	sum := sha256.Sum256([]byte(k))
	return hex.EncodeToString(sum[:])
}

func keyMatches(hash, k string) bool {
	if hash == "" || k == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(hash), []byte(hashKey(k))) == 1
}

// ---------- Enkripsi rahasia (AES-256-GCM) ----------

type secretBox struct{ aead cipher.AEAD }

func loadSecretBox(dataDir string) (*secretBox, error) {
	var key []byte
	if env := strings.TrimSpace(os.Getenv("SIBERSENTRI_SECRET_KEY")); env != "" {
		k, err := hex.DecodeString(env)
		if err != nil || len(k) != 32 {
			return nil, errors.New("SIBERSENTRI_SECRET_KEY harus 64 karakter hex (32 byte)")
		}
		key = k
	} else {
		path := filepath.Join(dataDir, "secret.key")
		if b, err := os.ReadFile(path); err == nil {
			k, err := hex.DecodeString(strings.TrimSpace(string(b)))
			if err != nil || len(k) != 32 {
				return nil, fmt.Errorf("isi %s tidak valid", path)
			}
			key = k
		} else {
			key = make([]byte, 32)
			_, _ = rand.Read(key)
			if err := os.WriteFile(path, []byte(hex.EncodeToString(key)), 0o600); err != nil {
				return nil, err
			}
		}
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &secretBox{aead}, nil
}

// seal mengenkripsi teks; string kosong tetap kosong.
func (b *secretBox) seal(plain string) string {
	if plain == "" {
		return ""
	}
	nonce := make([]byte, b.aead.NonceSize())
	_, _ = rand.Read(nonce)
	out := b.aead.Seal(nonce, nonce, []byte(plain), nil)
	return "enc:" + base64.StdEncoding.EncodeToString(out)
}

func (b *secretBox) open(sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, "enc:"))
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", errors.New("data terenkripsi rusak")
	}
	n := b.aead.NonceSize()
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return "", errors.New("kunci enkripsi tidak cocok dengan data")
	}
	return string(plain), nil
}

// ---------- Sesi login ----------

const sessionTTL = 12 * time.Hour

type Session struct {
	Token   string
	Email   string
	Expires time.Time
}

// newToken: token acak 256 bit. Yang disimpan di server hanya hash-nya.
func newToken() string { return randomHex(32) }

// ---------- Rate limiting (sliding window per kunci) ----------

type rateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string][]time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, hits: map[string][]time.Time{}}
}

// allow mencatat satu percobaan; false = melewati batas. retry = sisa waktu tunggu.
func (rl *rateLimiter) allow(key string) (ok bool, retry time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	list := pruneTimes(rl.hits[key], now, rl.window)
	if len(list) >= rl.limit {
		rl.hits[key] = list
		return false, rl.window - now.Sub(list[0])
	}
	rl.hits[key] = append(list, now)
	return true, 0
}

// reset dipakai setelah login berhasil agar percobaan gagal sebelumnya tidak terus menghitung.
func (rl *rateLimiter) reset(key string) {
	rl.mu.Lock()
	delete(rl.hits, key)
	rl.mu.Unlock()
}

func tooMany(w http.ResponseWriter, retry time.Duration, msg string) {
	secs := int(retry.Seconds()) + 1
	w.Header().Set("Retry-After", fmt.Sprint(secs))
	writeErr(w, http.StatusTooManyRequests, fmt.Sprintf("%s Coba lagi dalam %d detik.", msg, secs))
}

// clientIP: di belakang tunnel Cloudflare / proxy Vite, IP asli ada di header.
// Backend hanya mendengarkan 127.0.0.1, jadi header ini hanya bisa diisi proxy lokal.
func clientIP(r *http.Request) string {
	for _, h := range []string{"CF-Connecting-IP", "X-Forwarded-For"} {
		if v := strings.TrimSpace(strings.Split(r.Header.Get(h), ",")[0]); v != "" {
			return v
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---------- Audit trail ----------

type AuditEntry struct {
	ID     int    `json:"id"`
	Time   string `json:"time"` // contoh: "19 Nov 2026 10:42:11"
	User   string `json:"user"`
	Role   string `json:"role"`
	Action string `json:"action"`
	Target string `json:"target"`
	IP     string `json:"ip"`
	Result string `json:"result"` // "Berhasil" | "Gagal" | "Ditolak"
}

const auditMax = 1000

// audit mencatat satu aksi. Dipanggil dengan s.mu terkunci.
func (s *Store) audit(u *User, r *http.Request, action, target, result string) {
	s.auditSeq++
	now := time.Now()
	e := AuditEntry{ID: s.auditSeq, Time: formatDate(now) + " " + now.Format("15:04:05"), Action: action, Target: target, Result: result}
	if u != nil {
		e.User, e.Role = u.Email, u.Role
	}
	if r != nil {
		e.IP = clientIP(r)
	}
	s.auditLog = append([]AuditEntry{e}, s.auditLog...)
	if len(s.auditLog) > auditMax {
		s.auditLog = s.auditLog[:auditMax]
	}
	s.dirty = true
}
