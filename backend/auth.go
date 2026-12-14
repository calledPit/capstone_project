package main

import (
	"context"
	"fmt"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"time"
)

// BE-01: login dengan peran (Admin/Analis). FE-01: kelola akun.
//
// Login menghasilkan token sesi acak (berlaku 12 jam). Browser mengirimnya di header
// Authorization: Bearer <token>. Server hanya menyimpan hash token.

type ctxKey struct{}

// currentUser mengembalikan salinan data pengguna yang sedang login (diisi middleware auth).
func currentUser(r *http.Request) *User {
	u, _ := r.Context().Value(ctxKey{}).(*User)
	return u
}

var (
	loginLimiter = newRateLimiter(5, 5*time.Minute)    // 5 percobaan per IP per 5 menit
	apiLimiter   = newRateLimiter(300, time.Minute)    // 300 request per sesi per menit
	ingestLimit  = newRateLimiter(120, 10*time.Second) // 120 event per aplikasi per 10 detik
)

func bearer(r *http.Request) string {
	if t := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")); t != "" && t != r.Header.Get("Authorization") {
		return t
	}
	// EventSource (SSE) tidak bisa mengirim header, jadi token boleh lewat query khusus untuk /api/stream
	if r.URL.Path == "/api/stream" {
		return r.URL.Query().Get("token")
	}
	return ""
}

// auth memastikan request membawa sesi yang valid. roles kosong = semua peran boleh.
func (api *API) auth(h http.HandlerFunc, roles ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := bearer(r)
		if tok == "" {
			writeErr(w, 401, "Sesi tidak ditemukan. Silakan masuk kembali.")
			return
		}
		s := api.s
		s.mu.RLock()
		sess := s.sessions[hashKey(tok)]
		var u *User
		if sess != nil && time.Now().Before(sess.Expires) {
			if x := s.userByEmail(sess.Email); x != nil && x.Active {
				c := *x
				u = &c
			}
		}
		s.mu.RUnlock()
		if u == nil {
			writeErr(w, 401, "Sesi berakhir. Silakan masuk kembali.")
			return
		}
		if ok, retry := apiLimiter.allow(hashKey(tok)); !ok {
			tooMany(w, retry, "Terlalu banyak request.")
			return
		}
		if len(roles) > 0 && !slices.Contains(roles, u.Role) {
			s.mu.Lock()
			s.audit(u, r, "Akses ditolak", r.Method+" "+r.URL.Path, "Ditolak")
			s.mu.Unlock()
			writeErr(w, 403, "Peran Anda ("+u.Role+") tidak memiliki akses ke fitur ini.")
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	}
}

func (api *API) admin(h http.HandlerFunc) http.HandlerFunc { return api.auth(h, RoleAdmin) }

// ---------- Login / logout ----------

func (api *API) login(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if ok, retry := loginLimiter.allow(ip); !ok {
		api.s.mu.Lock()
		api.s.audit(nil, r, "Login diblokir (rate limit)", "", "Ditolak")
		api.s.mu.Unlock()
		tooMany(w, retry, "Terlalu banyak percobaan login.")
		return
	}
	var body struct{ Email, Password string }
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	email := strings.TrimSpace(body.Email)

	s := api.s
	s.mu.RLock()
	var hash string
	var active bool
	if u := s.userByEmail(email); u != nil {
		hash, active = u.PasswordHash, u.Active
	}
	s.mu.RUnlock()

	// Hash dihitung di luar kunci (PBKDF2 sengaja lambat)
	ok := hash != "" && checkPassword(hash, body.Password)

	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.userByEmail(email)
	if !ok || u == nil {
		s.audit(&User{Email: email}, r, "Login", "", "Gagal")
		writeErr(w, 401, "Email atau password salah.")
		return
	}
	if !active {
		s.audit(u, r, "Login (akun nonaktif)", "", "Ditolak")
		writeErr(w, 403, "Akun Anda dinonaktifkan. Hubungi admin.")
		return
	}
	loginLimiter.reset(ip)
	tok := newToken()
	now := time.Now()
	s.sessions[hashKey(tok)] = &Session{Token: hashKey(tok), Email: u.Email, Expires: now.Add(sessionTTL)}
	for k, ss := range s.sessions { // bersihkan sesi kedaluwarsa
		if now.After(ss.Expires) {
			delete(s.sessions, k)
		}
	}
	u.LastLogin = formatDate(now) + " " + now.Format("15:04")
	s.audit(u, r, "Login", "", "Berhasil")
	writeJSON(w, 200, map[string]any{"user": u, "token": tok})
}

func (api *API) logout(w http.ResponseWriter, r *http.Request) {
	s := api.s
	s.mu.Lock()
	delete(s.sessions, hashKey(bearer(r)))
	s.audit(currentUser(r), r, "Logout", "", "Berhasil")
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, currentUser(r))
}

// ---------- Kelola akun (Admin) ----------

func (api *API) listUsers(w http.ResponseWriter, r *http.Request) {
	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	writeJSON(w, 200, api.s.users)
}

func validRole(role string) bool { return role == RoleAdmin || role == RoleAnalis }

func validPassword(pw string) string {
	if len(pw) < 8 {
		return "Password minimal 8 karakter."
	}
	return ""
}

func (api *API) createUser(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name, Email, Role, Password string }
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	body.Name, body.Email = strings.TrimSpace(body.Name), strings.ToLower(strings.TrimSpace(body.Email))
	switch {
	case body.Name == "":
		writeErr(w, 400, "Nama wajib diisi.")
		return
	case !validEmail(body.Email):
		writeErr(w, 400, "Format email tidak valid.")
		return
	case !validRole(body.Role):
		writeErr(w, 400, "Peran harus Admin atau Analis.")
		return
	}
	if msg := validPassword(body.Password); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	hash := hashPassword(body.Password)

	s := api.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.userByEmail(body.Email) != nil {
		writeErr(w, 409, "Email sudah dipakai akun lain.")
		return
	}
	s.userSeq++
	u := &User{ID: fmt.Sprintf("usr-%d", s.userSeq), Name: body.Name, Email: body.Email, Role: body.Role, Active: true,
		CreatedAt: formatDate(time.Now()), LastLogin: "-", PasswordHash: hash}
	s.users = append(s.users, u)
	s.audit(currentUser(r), r, "Tambah akun", u.Email+" ("+u.Role+")", "Berhasil")
	writeJSON(w, 201, u)
}

func validEmail(e string) bool {
	a, err := mail.ParseAddress(e)
	return err == nil && a.Address == e && strings.Contains(e, ".")
}

// activeAdmins menghitung admin aktif selain pengecualian, agar admin terakhir tidak bisa dihapus/diturunkan.
func (s *Store) activeAdmins(except string) int {
	n := 0
	for _, u := range s.users {
		if u.ID != except && u.Active && u.Role == RoleAdmin {
			n++
		}
	}
	return n
}

func (api *API) updateUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     *string `json:"name"`
		Role     *string `json:"role"`
		Active   *bool   `json:"active"`
		Password *string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "Format request tidak valid.")
		return
	}
	var hash string
	if body.Password != nil && *body.Password != "" {
		if msg := validPassword(*body.Password); msg != "" {
			writeErr(w, 400, msg)
			return
		}
		hash = hashPassword(*body.Password)
	}

	s := api.s
	s.mu.Lock()
	defer s.mu.Unlock()
	me := currentUser(r)
	u := s.userByID(r.PathValue("id"))
	if u == nil {
		writeErr(w, 404, "Akun tidak ditemukan.")
		return
	}
	demote := body.Role != nil && *body.Role != RoleAdmin || body.Active != nil && !*body.Active
	if u.Role == RoleAdmin && u.Active && demote && s.activeAdmins(u.ID) == 0 {
		writeErr(w, 400, "Harus ada minimal satu Admin aktif.")
		return
	}
	var changes []string
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" && strings.TrimSpace(*body.Name) != u.Name {
		u.Name = strings.TrimSpace(*body.Name)
		changes = append(changes, "nama")
	}
	if body.Role != nil && *body.Role != u.Role {
		if !validRole(*body.Role) {
			writeErr(w, 400, "Peran harus Admin atau Analis.")
			return
		}
		changes = append(changes, "peran "+u.Role+" → "+*body.Role)
		u.Role = *body.Role
	}
	if body.Active != nil && *body.Active != u.Active {
		u.Active = *body.Active
		if u.Active {
			changes = append(changes, "diaktifkan")
		} else {
			changes = append(changes, "dinonaktifkan")
			s.dropSessions(u.Email)
		}
	}
	if hash != "" {
		u.PasswordHash = hash
		changes = append(changes, "password direset")
		if u.Email != me.Email {
			s.dropSessions(u.Email) // paksa login ulang dengan password baru
		}
	}
	if len(changes) > 0 {
		s.audit(me, r, "Ubah akun", u.Email+": "+strings.Join(changes, ", "), "Berhasil")
	}
	writeJSON(w, 200, u)
}

func (s *Store) dropSessions(email string) {
	for k, ss := range s.sessions {
		if strings.EqualFold(ss.Email, email) {
			delete(s.sessions, k)
		}
	}
}

func (api *API) deleteUser(w http.ResponseWriter, r *http.Request) {
	s := api.s
	s.mu.Lock()
	defer s.mu.Unlock()
	me := currentUser(r)
	id := r.PathValue("id")
	i := slices.IndexFunc(s.users, func(u *User) bool { return u.ID == id })
	if i < 0 {
		writeErr(w, 404, "Akun tidak ditemukan.")
		return
	}
	u := s.users[i]
	if strings.EqualFold(u.Email, me.Email) {
		writeErr(w, 400, "Anda tidak dapat menghapus akun sendiri.")
		return
	}
	if u.Role == RoleAdmin && u.Active && s.activeAdmins(u.ID) == 0 {
		writeErr(w, 400, "Harus ada minimal satu Admin aktif.")
		return
	}
	s.users = slices.Delete(s.users, i, i+1)
	s.dropSessions(u.Email)
	s.audit(me, r, "Hapus akun", u.Email, "Berhasil")
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Audit trail (Admin) ----------

func (api *API) listAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	user, kw := q.Get("user"), strings.ToLower(strings.TrimSpace(q.Get("q")))
	api.s.mu.RLock()
	defer api.s.mu.RUnlock()
	out := []AuditEntry{}
	for _, e := range api.s.auditLog {
		if user != "" && e.User != user {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(e.Action+" "+e.Target+" "+e.User+" "+e.IP), kw) {
			continue
		}
		out = append(out, e)
		if len(out) >= 200 {
			break
		}
	}
	writeJSON(w, 200, map[string]any{"items": out, "total": len(api.s.auditLog)})
}
