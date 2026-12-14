# SiberSentri

Platform pemantauan keamanan siber terpusat berbasis AI (DEPD). Fitur mengikuti Laporan Pelaksanaan Sprint: 21 user story pada jalur Frontend, Backend, dan LLM.

| Bagian    | Stack                                  | Port |
|-----------|----------------------------------------|------|
| frontend/ | React 19 + Vite + Tailwind CSS         | 6002 |
| backend/  | Go 1.26 (standard library), file database JSON | 6003 |

Port 6000 tidak dipakai karena diblokir browser (`ERR_UNSAFE_PORT`).
Frontend memanggil backend lewat proxy Vite (`/api` → `127.0.0.1:6003`), jadi cukup satu domain dan tidak perlu CORS.

## Menjalankan

Tiga terminal:

```bash
# 1. Backend Go
cd backend && go run .

# 2. Frontend
cd frontend && npm install && npm run dev

# 3. (opsional) akses publik lewat Cloudflare Tunnel
cloudflared tunnel run sibersentri
```

- Lokal: http://localhost:6002
- Publik: https://sibersentri.puspita.dev (konfigurasi di `C:\Users\Pita\.cloudflared\config.yml`)
- Login demo (password `password123`):
  - Admin: `raka@perusahaan.com` (akses penuh)
  - Analis: `dina@perusahaan.com` (memantau, menangani alert, laporan, evaluasi model; tidak dapat mengubah aplikasi, notifikasi, akun, atau konfigurasi model)

Data disimpan di `backend/data/sibersentri-db.json` dan tetap ada saat backend di-restart. Hapus file itu untuk kembali ke data awal. Folder `backend/data/` (database dan kunci enkripsi) tidak ikut di-commit.

## Fitur per user story

| Story | Implementasi |
|-------|--------------|
| BE-01, FE-01 | Login dengan sesi (token acak, berlaku 12 jam) dan peran Admin/Analis yang dicek di server. Halaman **Akun dan Audit Trail** untuk menambah akun, mengubah peran, menonaktifkan, mereset password, dan menghapus akun. |
| BE-02, FE-05 | Tambah dan kelola aplikasi yang dipantau (khusus Admin). |
| BE-03, BE-04 | Ingest event `POST /api/events/{appId}`. Event dinormalisasi (method, path, query string, decode URL, validasi IP), disimpan ke log (5.000 terakhir), dan tampil di **Log event terbaru** pada halaman Aplikasi. |
| BE-06 | REST API insiden, statistik, dan laporan (lihat tabel API). |
| LLM-01 | Dataset berlabel `backend/dataset/attack_logs.jsonl` (64 sampel, 8 jenis serangan dan normal), disusun dari contoh payload publik (OWASP Testing Guide, daftar payload umum) ditambah lalu lintas normal yang mirip serangan. |
| LLM-02, LLM-03 | Klasifikasi oleh LLM lokal lewat Ollama: jenis serangan, skor risiko 0-100, dan penjelasan. Aturan regex dan pola waktu menjadi cadangan bila LLM nonaktif atau gagal. Mesin yang dipakai tercatat di setiap alert. |
| LLM-04 | Halaman **Model AI**: evaluasi pada dataset dengan akurasi, precision, recall, F1 per jenis, confusion matrix, false positive, dan latensi rata-rata/p95. |
| BE-05, FE-07 | Notifikasi Telegram/email sesuai penerima, jenis serangan, dan tingkat bahaya minimum. |
| BE-07, FE-08 | Laporan PDF/CSV dengan bagian Rekomendasi; unduhan memakai sesi login. |
| BE-08 | Rate limiting (login 5x per IP per 5 menit, API 300/menit per sesi, ingest 120 event per aplikasi per 10 detik), password PBKDF2-SHA256, API key disimpan sebagai hash SHA-256, token bot dan password SMTP dienkripsi AES-256-GCM di file database, serta audit trail aksi pengguna. |
| FE-02, FE-03, FE-06 | Dashboard, daftar dan detail alert dengan filter, panduan respons per jenis serangan. |
| FE-04 | Panel alert real-time lewat Server-Sent Events (`/api/stream`); polling 30 detik sebagai cadangan. |
| FE-09 | Tampilan responsif: navigasi bawah di mobile, tabel dapat digulir di dalam kartu, mode gelap. |

## Mengaktifkan LLM lokal (opsional)

Tanpa LLM, klasifikasi memakai aturan cadangan. Untuk memakai model lokal:

```bash
# pasang Ollama dari https://ollama.com, lalu
ollama pull qwen2.5:3b
```

Buka halaman **Model AI** sebagai Admin, isi URL `http://127.0.0.1:11434` dan nama model, tekan **Uji koneksi**, aktifkan, lalu **Simpan**. Jalankan **Jalankan evaluasi** untuk membandingkan hasilnya dengan aturan cadangan. Konfigurasi awal juga bisa lewat env `SIBERSENTRI_LLM_URL` dan `SIBERSENTRI_LLM_MODEL`.

Kunci enkripsi rahasia dibuat otomatis di `backend/data/secret.key`, atau bisa diberikan lewat env `SIBERSENTRI_SECRET_KEY` (64 karakter hex). Jika kunci hilang, token dan password kanal notifikasi yang tersimpan tidak bisa dibuka dan perlu diisi ulang.

## Mencoba webhook (event dari aplikasi pelanggan)

Aplikasi HRIS memakai API key demo `sbr_demo_hris`. Aplikasi baru mendapat key sendiri yang ditampilkan sekali di halaman Tambah Aplikasi.

```bash
# SQL Injection -> alert Kritis + notifikasi + toast di dashboard (langsung, lewat SSE)
curl -X POST https://sibersentri.puspita.dev/api/events/hris \
  -H "Authorization: Bearer sbr_demo_hris" -H "Content-Type: application/json" \
  -d '{"event":"request","ip":"203.0.113.99","method":"GET","path":"/api/employee/search","payload":"q=1 UNION SELECT password FROM users","response":200}'

# XSS
  -d '{"event":"request","ip":"203.0.113.5","path":"/comment","payload":"<script>alert(1)</script>"}'

# Brute force: kirim 5x dalam 5 menit dari IP yang sama, dengan user yang sama
  -d '{"event":"login_failed","ip":"198.51.100.200","path":"/login","user":"admin"}'
# Credential stuffing: seperti brute force, tapi minimal 3 user berbeda

# Command injection (Kritis jika response 2xx)
  -d '{"event":"request","ip":"203.0.113.9","path":"/tools/ping","payload":"host=1.1.1.1; whoami","response":200}'
# Path traversal
  -d '{"event":"request","ip":"203.0.113.9","path":"/download","payload":"file=../../etc/passwd","response":403}'
# Akses tidak sah: file sensitif, atau 401/403 ke halaman admin, atau "event":"access_denied"
  -d '{"event":"request","ip":"203.0.113.9","path":"/.env","response":403}'
# Request flooding: 20 request dari IP yang sama dalam 10 detik
```

Klasifikasi saat ini memakai aturan regex (`backend/classify.go`) sebagai pengganti sementara model AI lokal.
Jenis yang dikenali: SQL Injection, XSS, Brute Force, Credential Stuffing, Path Traversal, Command Injection, Request Flooding, dan Akses Tidak Sah.
Donut di dashboard tetap 4 kelompok; jenis baru masuk ke "Lainnya".

## Rekomendasi pada laporan

Pratinjau laporan memuat bagian **Rekomendasi** (masukan usability testing P2, `backend/recommend.go`):

- **Laporan umum**: tiga issue utama per jenis serangan, dengan aplikasi terdampak, jumlah kejadian, prioritas, dan satu saran tindakan.
- **Laporan rinci**: rekomendasi per issue (satu endpoint yang diserang), dengan frekuensi kejadian, tingkat bahaya tertinggi, prioritas, dan langkah penanganan.

Pratinjau di layar sengaja ringkas (angka utama, sebaran tingkat bahaya, 3 issue prioritas). Isi lengkap ada di file yang diunduh. File dibuat backend saat diunduh (`backend/export.go`): PDF memakai penulis PDF sederhana tanpa library luar (`backend/pdf.go`), CSV memakai UTF-8 dengan BOM agar terbaca di Excel.

Prioritas penanganan (Segera, Tinggi, Sedang, Rendah) mengikuti tingkat bahaya tertinggi, lalu naik satu tingkat jika kejadiannya 30 kali atau lebih. Di produk, teks rekomendasi disusun oleh model AI lokal; mockup memakai templat per jenis serangan.

## Notifikasi Telegram / email

Menu **Konfigurasi Notifikasi** mengatur ke mana alert diteruskan: penerima, kanal (Telegram atau email), jenis serangan, dan tingkat bahaya minimum. Alert Kritis selalu dikirim ke semua penerima aktif.

Halaman ini punya tiga tab: **Penerima**, **Telegram**, dan **Email (SMTP)**. Kanal yang belum dikonfigurasi berjalan dalam **mode simulasi** (pengiriman hanya dicatat, tidak benar-benar dikirim).

- **Telegram**: buat bot lewat @BotFather, tempel token di tab Telegram, lalu klik *Uji koneksi*. Penerima harus membuka bot dan menekan **Start** (bot tidak bisa mengirim ke nomor HP). Token juga bisa diisi saat start lewat env `SIBERSENTRI_TELEGRAM_TOKEN`.
- **Email**: isi host, port, keamanan (STARTTLS/SSL/tanpa enkripsi), akun, dan alamat pengirim di tab Email (SMTP), lalu *Kirim email uji*. Tersedia isi cepat untuk Gmail, Outlook, dan Yahoo. Gmail memerlukan App Password.

Token bot dan password SMTP disimpan terenkripsi di file database dan tidak pernah dikirim balik ke browser; yang ditampilkan hanya bentuk tersamar seperti `••••ab12`. Jangan menyimpan token atau password ke dalam kode atau repository.

## API backend

Semua endpoint kecuali login, health, dan ingest event membutuhkan header `Authorization: Bearer <token>`. Endpoint aplikasi (ubah), konfigurasi notifikasi, akun, audit, dan konfigurasi model khusus Admin.

| Method | Endpoint                                  | Fungsi                                   |
|--------|-------------------------------------------|------------------------------------------|
| POST   | /api/auth/login                           | Login (mengembalikan token sesi)         |
| POST   | /api/auth/logout                          | Logout                                   |
| GET    | /api/auth/me                              | Pengguna yang sedang login               |
| GET    | /api/stream?token=                        | Stream alert real-time (SSE)             |
| GET    | /api/events?app=&limit=                   | Log event ternormalisasi                 |
| GET    | /api/model                                | Status LLM, dataset, evaluasi terakhir   |
| POST   | /api/model/evaluate                       | Jalankan evaluasi model                  |
| PATCH  | /api/model/config                         | Konfigurasi LLM (Admin)                  |
| POST   | /api/model/test                           | Uji koneksi LLM (Admin)                  |
| GET    | /api/users                                | Daftar akun (Admin)                      |
| POST   | /api/users                                | Tambah akun (Admin)                      |
| PATCH  | /api/users/{id}                           | Ubah nama, peran, status, password (Admin) |
| DELETE | /api/users/{id}                           | Hapus akun (Admin)                       |
| GET    | /api/audit?q=                             | Audit trail (Admin)                      |
| GET    | /api/dashboard                            | Statistik, traffic per jam, klasifikasi  |
| GET    | /api/applications                         | Daftar aplikasi                          |
| POST   | /api/applications                         | Tambah aplikasi (mengembalikan API key)  |
| GET    | /api/applications/{id}                    | Detail / status koneksi                  |
| POST   | /api/applications/{id}/test               | Event uji (simulasi koneksi)             |
| PATCH  | /api/applications/{id}                    | Ubah nama, deskripsi, konfigurasi worker |
| POST   | /api/applications/{id}/rotate-key         | Buat ulang API key (key lama dicabut)    |
| DELETE | /api/applications/{id}                    | Hapus aplikasi (riwayat alert tetap)     |
| GET    | /api/alerts?app=&type=&severity=&q=       | Daftar alert dengan filter               |
| GET    | /api/alerts/{id}                          | Detail alert                             |
| PATCH  | /api/alerts/{id}                          | Ubah status, catatan, checklist          |
| GET    | /api/notifications                        | Daftar notifikasi                        |
| POST   | /api/notifications/read-all               | Tandai semua dibaca                      |
| POST   | /api/notifications/{alertId}/read         | Tandai satu dibaca                       |
| GET    | /api/reports/summary?period=&app=         | Ringkasan laporan                        |
| GET    | /api/reports/exports                      | Riwayat ekspor                           |
| POST   | /api/reports/exports                      | Catat ekspor laporan baru                |
| GET    | /api/reports/exports/{file}               | Unduh file laporan (PDF atau CSV)        |
| GET    | /api/notification-config                  | Kanal, penerima, riwayat pengiriman      |
| PATCH  | /api/notification-config/channels/{id}    | Aktif/nonaktif + konfigurasi kanal (token bot / SMTP) |
| POST   | /api/notification-config/channels/{id}/test | Uji kanal (Telegram: cek token; Email: kirim email uji) |
| POST   | /api/notification-config/recipients       | Tambah penerima                          |
| PATCH  | /api/notification-config/recipients/{id}  | Ubah penerima                            |
| DELETE | /api/notification-config/recipients/{id}  | Hapus penerima                           |
| POST   | /api/notification-config/recipients/{id}/test | Kirim pesan uji                      |
| POST   | /api/events/{appId}                       | Ingest event (webhook, butuh API key)    |

## Design system

Palet **Ungu Malam** mengikuti referensi desain: ungu sebagai warna merek, kuning sebagai aksen grafik, latar hampir hitam pada tema gelap. Logo (`frontend/src/assets/logo.png`, diimpor lewat Vite agar nama file ber-hash dan tidak tertahan cache) memakai dua tone ungu `#a78bfa` dan `#7c3aed`; versi asli biru-teal disimpan di `frontend/src/assets/logo-teal.png`. Semua token ada di `frontend/src/index.css`:

- `brand-*` untuk tombol, tautan, fokus, dan grafik; `accent` (kuning) hanya untuk garis pembanding grafik.
- `slate-*`, `surface`, `page`, `side` untuk netral; nilainya otomatis berganti pada tema gelap.
- Merah, oranye, kuning, dan hijau **hanya** untuk tingkat bahaya dan status.
- Font: Outfit (judul) dan Inter (teks).

Tema terang/gelap diatur lewat atribut `data-theme` pada `<html>` (`src/theme.js`). Pilihan pengguna disimpan di browser; tanpa pilihan, mengikuti pengaturan sistem. Kotak kode (bukti log, contoh curl) dan sidebar selalu gelap dengan warna tetap.

## Struktur

- `backend/main.go`: server HTTP. `handlers.go`: endpoint. `store.go`: data awal (seed). `persist.go`: file database.
- `backend/auth.go`: sesi, peran, kelola akun, audit trail. `security.go`: hash password, enkripsi, rate limiting.
- `backend/events.go`: normalisasi dan log event. `classify.go`: aturan cadangan dan panduan respons. `llm.go`: klasifikasi LLM lokal. `evaluate.go` + `dataset/`: evaluasi model. `stream.go`: SSE.
- `frontend/src/api.js`: klien API dan hook `useApi` (dengan polling).
- `frontend/src/data/store.jsx`: user yang login, sesi, dan notifikasi real-time (SSE).
- `frontend/src/pages/`: satu file per layar HiFi.

| Route               | Layar HiFi                         | Langkah journey |
|---------------------|------------------------------------|-----------------|
| `/`                 | Login                              | 1               |
| `/applications`     | Aplikasi Terintegrasi              | 2               |
| `/applications/new` | Tambah Aplikasi + uji koneksi      | 2–4             |
| `/applications/:id` | Kelola Aplikasi (di luar HiFi)     | -               |
| `/dashboard`        | Dashboard Monitoring + notifikasi  | 5–6             |
| `/alerts`           | Daftar Alert                       | 7               |
| `/alerts/:id`       | Detail Alert + panduan respons     | 8–10            |
| `/reports`          | Ekspor Laporan                     | 11–12           |
| `/notification-settings` | Konfigurasi Notifikasi (masukan usability testing P1) | 6 |
