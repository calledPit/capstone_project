// Form konfigurasi kanal notifikasi: Telegram (token bot) dan Email (server SMTP).
// Token dan password tidak pernah dikirim balik oleh backend; kolomnya kosong = tetap pakai yang tersimpan.
import { useState } from 'react'
import { Button, Card, Select, Toggle } from './ui'
import { api } from '../api'

export const inputCls =
  'w-full rounded-xl border border-slate-300 bg-surface px-3 py-2 text-sm outline-none transition focus:border-brand-500 focus:ring-2 focus:ring-brand-100'

function Field({ label, hint, children, className = '' }) {
  return (
    <label className={`block ${className}`}>
      <span className="mb-1.5 block text-xs font-medium">{label}</span>
      {children}
      {hint && <span className="mt-1 block text-xs text-slate-500">{hint}</span>}
    </label>
  )
}

export function StatusDot({ channel }) {
  const cls = !channel.enabled ? 'bg-slate-300' : !channel.live ? 'bg-amber-400' : channel.verified ? 'bg-green-500' : 'bg-brand-400'
  return <span className={`inline-block h-2 w-2 shrink-0 rounded-full ${cls}`} aria-hidden="true" />
}

function ChannelHeader({ channel, title, onToggle, busy }) {
  return (
    <div className="mb-5 flex flex-wrap items-start justify-between gap-4 border-b border-slate-100 pb-5">
      <div>
        <h2 className="text-lg font-semibold">{title}</h2>
        <p className="mt-1 flex items-center gap-2 text-sm text-slate-500">
          <StatusDot channel={channel} />
          {channel.enabled ? channel.status : 'Kanal nonaktif, tidak ada notifikasi yang dikirim lewat kanal ini'}
        </p>
      </div>
      <label className="flex items-center gap-3 text-sm">
        Kanal aktif
        <Toggle checked={channel.enabled} disabled={busy} label={`Aktifkan ${channel.name}`} onChange={onToggle} />
      </label>
    </div>
  )
}

function useAction(setFlash, onChanged) {
  const [busy, setBusy] = useState('')
  const run = async (key, fn) => {
    setBusy(key)
    try {
      const msg = await fn()
      if (msg) setFlash({ ok: true, text: msg })
      await onChanged()
    } catch (e) {
      setFlash({ ok: false, text: e.message })
    } finally {
      setBusy('')
    }
  }
  return [busy, run]
}

export function TelegramSettings({ channel, onChanged, setFlash }) {
  const c = channel.config
  const [token, setToken] = useState('')
  const [show, setShow] = useState(false)
  const [busy, run] = useAction(setFlash, onChanged)

  const save = (e) => {
    e.preventDefault()
    run('save', async () => {
      await api.updateChannel('telegram', { botToken: token })
      setToken('')
      return 'Token bot disimpan. Klik Uji koneksi untuk memastikan token benar.'
    })
  }

  return (
    <Card>
      <ChannelHeader channel={channel} title="Bot Telegram" busy={busy === 'toggle'}
        onToggle={(v) => run('toggle', () => api.updateChannel('telegram', { enabled: v }))} />

      <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,0.8fr)]">
        <form onSubmit={save} className="space-y-4">
          <Field
            label="Token bot"
            hint={c.tokenSet ? `Tersimpan (${c.tokenPreview}).` : 'Token dari @BotFather.'}
          >
            <div className="flex gap-2">
              <input
                type={show ? 'text' : 'password'}
                value={token}
                onChange={(e) => setToken(e.target.value)}
                autoComplete="off"
                spellCheck="false"
                placeholder={c.tokenSet ? c.tokenPreview : '123456789:AAHf…'}
                className={`${inputCls} font-mono`}
              />
              <Button type="button" variant="outline" onClick={() => setShow((s) => !s)} className="shrink-0">{show ? 'Sembunyikan' : 'Tampilkan'}</Button>
            </div>
          </Field>
          {c.botName && <p className="text-sm">Bot: <b>@{c.botName}</b></p>}

          <div className="flex flex-wrap gap-3">
            <Button type="submit" disabled={!token.trim() || !!busy}>{busy === 'save' ? 'Menyimpan…' : 'Simpan token'}</Button>
            <Button type="button" variant="outline" disabled={!c.tokenSet || !!busy}
              onClick={() => run('test', async () => (await api.testChannel('telegram')).message)}>
              {busy === 'test' ? 'Menguji…' : 'Uji koneksi'}
            </Button>
            {c.tokenSet && (
              <Button type="button" variant="outline" disabled={!!busy} className="text-red-600"
                onClick={() => run('remove', async () => { await api.updateChannel('telegram', { removeToken: true }); return 'Token dihapus. Telegram kembali ke mode simulasi.' })}>
                Hapus token
              </Button>
            )}
          </div>
        </form>

        <div className="rounded-2xl bg-slate-50 p-5 text-sm">
          <p className="mb-3 font-semibold">Cara menyiapkan bot</p>
          <ol className="list-decimal space-y-2 pl-5 text-slate-600">
            <li>Buat bot lewat <b>@BotFather</b> (<code className="rounded bg-slate-100 px-1">/newbot</code>).</li>
            <li>Tempel token di kolom token, lalu simpan.</li>
            <li>Penerima menekan <b>Start</b> pada bot.</li>
          </ol>
        </div>
      </div>
    </Card>
  )
}

const securityOptions = [
  { value: 'starttls', label: 'STARTTLS (port 587)' },
  { value: 'ssl', label: 'SSL/TLS (port 465)' },
  { value: 'none', label: 'Tanpa enkripsi (port 25)' },
]
const defaultPort = { starttls: 587, ssl: 465, none: 25 }
const presets = [
  { name: 'Gmail', host: 'smtp.gmail.com', port: 587, security: 'starttls' },
  { name: 'Outlook / Microsoft 365', host: 'smtp.office365.com', port: 587, security: 'starttls' },
  { name: 'Yahoo', host: 'smtp.mail.yahoo.com', port: 465, security: 'ssl' },
]

export function EmailSettings({ channel, onChanged, setFlash, defaultTestTo = '' }) {
  const c = channel.config
  const [form, setForm] = useState({
    host: c.host, port: c.port || 587, security: c.security || 'starttls', username: c.username, password: '', from: c.from, fromName: c.fromName,
  })
  const [testTo, setTestTo] = useState(defaultTestTo)
  const [busy, run] = useAction(setFlash, onChanged)
  const set = (k) => (v) => setForm((f) => ({ ...f, [k]: v }))
  const configured = !!(c.host && c.from)

  // Ganti jenis keamanan: port ikut berubah jika masih memakai port bawaan
  const setSecurity = (v) =>
    setForm((f) => ({ ...f, security: v, port: Object.values(defaultPort).includes(Number(f.port)) ? defaultPort[v] : f.port }))

  const save = (e) => {
    e.preventDefault()
    run('save', async () => {
      await api.updateChannel('email', { ...form, port: Number(form.port) })
      setForm((f) => ({ ...f, password: '' }))
      return 'Konfigurasi SMTP disimpan. Kirim email uji untuk memastikan pengaturan benar.'
    })
  }

  return (
    <Card>
      <ChannelHeader channel={channel} title="Server email (SMTP)" busy={busy === 'toggle'}
        onToggle={(v) => run('toggle', () => api.updateChannel('email', { enabled: v }))} />

      <form onSubmit={save}>
        <div className="mb-5 flex flex-wrap items-center gap-2 text-sm">
          <span className="text-slate-500">Isi cepat:</span>
          {presets.map((p) => (
            <button key={p.name} type="button"
              onClick={() => setForm((f) => ({ ...f, host: p.host, port: p.port, security: p.security }))}
              className="rounded-full border border-slate-200 px-3 py-1 text-xs font-medium transition hover:border-brand-300 hover:text-brand-600">
              {p.name}
            </button>
          ))}
        </div>

        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
          <Field label="Host SMTP" className="md:col-span-2">
            <input value={form.host} onChange={(e) => set('host')(e.target.value)} placeholder="smtp.perusahaan.com" className={inputCls} />
          </Field>
          <Field label="Keamanan koneksi">
            <Select value={form.security} onChange={setSecurity} options={securityOptions} />
          </Field>
          <Field label="Port">
            <input type="number" min="1" max="65535" value={form.port} onChange={(e) => set('port')(e.target.value)} className={inputCls} />
          </Field>
          <Field label="Username" className="md:col-span-2">
            <input value={form.username} onChange={(e) => set('username')(e.target.value)} autoComplete="off" placeholder="notifikasi@perusahaan.com" className={inputCls} />
          </Field>
          <Field label="Password" className="md:col-span-2"
            hint={c.passwordSet ? 'Tersimpan.' : 'Gmail memakai App Password.'}>
            <input type="password" value={form.password} onChange={(e) => set('password')(e.target.value)} autoComplete="new-password"
              placeholder={c.passwordSet ? '••••••••' : ''} className={inputCls} />
          </Field>
          <Field label="Alamat pengirim" className="md:col-span-2">
            <input type="email" value={form.from} onChange={(e) => set('from')(e.target.value)} placeholder="sibersentri@perusahaan.com" className={inputCls} />
          </Field>
          <Field label="Nama pengirim" className="md:col-span-2">
            <input value={form.fromName} onChange={(e) => set('fromName')(e.target.value)} placeholder="SiberSentri" className={inputCls} />
          </Field>
        </div>

        <div className="mt-5 flex justify-end">
          <Button type="submit" disabled={!!busy}>{busy === 'save' ? 'Menyimpan…' : 'Simpan konfigurasi'}</Button>
        </div>
      </form>

      <div className="mt-6 border-t border-slate-100 pt-5">
        <p className="mb-2 text-sm font-semibold">Kirim email uji</p>
        <div className="flex flex-wrap gap-3">
          <input type="email" value={testTo} onChange={(e) => setTestTo(e.target.value)} placeholder="alamat tujuan uji"
            className={`${inputCls} max-w-sm`} aria-label="Alamat email tujuan uji" />
          <Button variant="outline" disabled={!configured || !testTo || !!busy}
            onClick={() => run('test', async () => (await api.testChannel('email', { to: testTo })).message)}>
            {busy === 'test' ? 'Mengirim…' : 'Kirim email uji'}
          </Button>
        </div>
        {!configured && <p className="mt-2 text-xs text-slate-500">Simpan host dan alamat pengirim terlebih dahulu.</p>}
      </div>
    </Card>
  )
}
