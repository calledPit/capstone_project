import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { PageHeader } from '../components/Layout'
import { Button, Card, CopyField, RadioCard } from '../components/ui'
import { CheckIcon } from '../components/Icons'
import { api } from '../api'

const inputCls =
  'w-full rounded-lg border border-slate-300 bg-surface px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100 disabled:bg-slate-50'

const slug = (s) => s.toLowerCase().trim().replace(/[^a-z0-9]+/g, '-').replace(/(^-|-$)/g, '') || 'aplikasi'

export default function AddApplication() {
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [method, setMethod] = useState('webhook')
  const [db, setDb] = useState({ host: '', table: 'audit_log' })
  const [created, setCreated] = useState(null) // { application, apiKey }
  const [connected, setConnected] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  // 0 = belum, 1 = dibuat, 2 = menunggu event pertama, 3 = siap
  const step = !created ? 0 : connected ? 3 : 2

  const appId = created?.application.id ?? slug(name)
  const endpoint = `${window.location.origin}/api/events/${appId}`
  const apiKey = created?.apiKey ?? ''

  // Menunggu event pertama: cek status koneksi ke backend setiap 2 detik.
  useEffect(() => {
    if (!created || connected) return
    const t = setInterval(async () => {
      try {
        const app = await api.application(created.application.id)
        if (app.connected) setConnected(true)
      } catch {
        // abaikan, coba lagi
      }
    }, 2000)
    return () => clearInterval(t)
  }, [created, connected])

  // Worker audit log: simulasikan worker membaca baris pertama tabel audit log.
  useEffect(() => {
    if (!created || connected || method !== 'worker') return
    const t = setTimeout(() => api.testApplication(created.application.id).then(() => setConnected(true)), 2500)
    return () => clearTimeout(t)
  }, [created, connected, method])

  const submit = async (e) => {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      const res = await api.createApplication({ name, method, dbHost: db.host, dbTable: db.table })
      setCreated(res)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  const sendTestEvent = async () => {
    setBusy(true)
    try {
      await api.testApplication(created.application.id)
      setConnected(true)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  const locked = !!created
  const curl = `curl -X POST ${endpoint} \\
  -H "Authorization: Bearer ${apiKey || '<API key>'}" \\
  -H "Content-Type: application/json" \\
  -d '{"event":"login_failed","ip":"203.0.113.14","path":"/login"}'`

  const steps = [
    { title: 'Aplikasi dibuat', desc: 'Ditambahkan ke daftar pantauan.' },
    { title: 'Menunggu event pertama', desc: method === 'webhook' ? 'Jalankan perintah curl atau kirim event uji.' : 'Worker membaca tabel audit log.' },
    { title: 'Siap memantau', desc: 'Event tampil di dashboard.' },
  ]

  return (
    <>
      <PageHeader title="Tambah Aplikasi">
        <Button variant="outline" onClick={() => navigate('/applications')}>Batal</Button>
      </PageHeader>

      <div className="grid gap-5 pb-8 xl:grid-cols-[1.6fr_1fr]">
        <form onSubmit={submit}>
          <Card>
            <h2 className="mb-4 font-semibold">1. Informasi dasar</h2>
            <label className="mb-1 block text-xs font-medium">Nama aplikasi</label>
            <input value={name} disabled={locked} onChange={(e) => setName(e.target.value)} placeholder="Contoh: HRIS" className={`${inputCls} mb-4`} />

            <p className="mb-2 text-xs font-medium">Metode integrasi</p>
            <div className="mb-6 grid grid-cols-2 gap-3">
              <RadioCard checked={method === 'webhook'} onChange={() => !locked && setMethod('webhook')} title="Webhook / REST API" desc="Aplikasi mengirim event ke endpoint SiberSentri." />
              <RadioCard checked={method === 'worker'} onChange={() => !locked && setMethod('worker')} title="Worker audit log" desc="Worker membaca tabel audit log aplikasi." />
            </div>

            {method === 'webhook' ? (
              <>
                <h2 className="mb-4 font-semibold">2. Konfigurasi Webhook / REST API</h2>
                <label className="mb-1 block text-xs font-medium">Endpoint URL</label>
                <div className="mb-3"><CopyField value={endpoint} /></div>
                <label className="mb-1 block text-xs font-medium">API key</label>
                <div className="mb-1">
                  {created
                    ? <CopyField value={apiKey} display={`${apiKey.slice(0, 9)}••••••••••••`} />
                    : <div className="rounded-lg border border-dashed border-slate-300 px-3 py-2 text-xs text-slate-500">Dibuat otomatis setelah aplikasi disimpan.</div>}
                </div>
                {created && <p className="mb-3 text-xs text-orange-600">Simpan API key ini sekarang. Key hanya ditampilkan sekali.</p>}
                <pre className="mt-3 overflow-x-auto rounded-xl bg-[#18171d] p-4 font-mono text-xs leading-6 text-[#d9d6e6]">{curl}</pre>
              </>
            ) : (
              <>
                <h2 className="mb-4 font-semibold">2. Konfigurasi Worker audit log</h2>
                <label className="mb-1 block text-xs font-medium">Host database</label>
                <input value={db.host} disabled={locked} onChange={(e) => setDb({ ...db, host: e.target.value })} placeholder="Contoh: 10.0.0.12:5432" className={`${inputCls} mb-3`} />
                <label className="mb-1 block text-xs font-medium">Nama tabel audit log</label>
                <input value={db.table} disabled={locked} onChange={(e) => setDb({ ...db, table: e.target.value })} className={`${inputCls} mb-3`} />
              </>
            )}

            {error && <p className="mt-4 text-xs text-red-600">{error}</p>}

            <div className="mt-6 flex justify-end gap-3">
              <Button type="button" variant="outline" onClick={() => navigate('/applications')}>{step === 3 ? 'Ke daftar aplikasi' : 'Batal'}</Button>
              {step === 3 ? (
                <Button type="button" onClick={() => navigate('/dashboard')}>Lihat di dashboard</Button>
              ) : step === 2 && method === 'webhook' ? (
                <Button type="button" onClick={sendTestEvent} disabled={busy}>Kirim event uji</Button>
              ) : (
                <Button type="submit" disabled={busy || locked}>{locked ? 'Menguji koneksi…' : busy ? 'Menyimpan…' : 'Simpan & Uji Koneksi'}</Button>
              )}
            </div>
          </Card>
        </form>

        <div className="space-y-5">
          <Card title="Hasil uji koneksi">
            <ol className="space-y-6">
              {steps.map((s, i) => {
                const n = i + 1
                const state = step >= n && (n < step || step === 3) ? 'done' : step === n || (step === 2 && n === 2) ? 'active' : 'idle'
                return (
                  <li key={s.title} className="flex gap-3">
                    <span
                      className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-xs font-semibold ${
                        state === 'done' ? 'bg-brand-600 text-on-brand' : state === 'active' ? 'border-2 border-brand-600 text-brand-600' : 'border-2 border-slate-300 text-slate-400'
                      }`}
                    >
                      {state === 'done' ? <CheckIcon /> : n}
                    </span>
                    <div>
                      <p className={`text-sm font-semibold ${state === 'idle' ? 'text-slate-400' : ''}`}>
                        {s.title}
                        {state === 'active' && n === 2 && <span className="ml-2 animate-pulse text-xs font-normal text-brand-600">menunggu…</span>}
                      </p>
                      <p className="text-xs text-slate-500">{s.desc}</p>
                    </div>
                  </li>
                )
              })}
            </ol>
          </Card>

        </div>
      </div>
    </>
  )
}
