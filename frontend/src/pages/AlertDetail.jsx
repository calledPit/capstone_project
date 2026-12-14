import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ErrorBox, PageHeader } from '../components/Layout'
import { Button, Card, Checkbox, SeverityBadge, StatusBadge } from '../components/ui'
import { api, useApi } from '../api'
import { methodLabel } from '../data/constants'
import { useStore } from '../data/store'

function Field({ label, children }) {
  return (
    <div>
      <p className="text-xs text-slate-500">{label}</p>
      <p className="mt-0.5 text-sm font-semibold">{children}</p>
    </div>
  )
}

// key={id} supaya state catatan di-reset saat pindah ke alert lain
export default function AlertDetail() {
  const { id } = useParams()
  return <AlertDetailView key={id} id={id} />
}

function AlertDetailView({ id }) {
  const navigate = useNavigate()
  const { refreshNotifications } = useStore()
  const res = useApi(() => api.alert(id), [id])
  const [note, setNote] = useState(null) // null = belum diubah pengguna
  const [toast, setToast] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!toast) return
    const t = setTimeout(() => setToast(false), 4000)
    return () => clearTimeout(t)
  }, [toast])

  if (res.error) {
    return (
      <>
        <PageHeader title="Detail Alert" />
        <div className="pb-8 text-sm text-slate-500">
          {res.error.includes('tidak ditemukan') ? (
            <>Alert tidak ditemukan. <Link to="/alerts" className="text-brand-600">Kembali ke daftar</Link></>
          ) : <ErrorBox message={res.error} onRetry={res.reload} />}
        </div>
      </>
    )
  }
  if (!res.data) return <><PageHeader title="Detail Alert" /><p className="pb-8 text-sm text-slate-400">Memuat…</p></>

  const { alert, method } = res.data
  const done = alert.status === 'Ditangani'
  const noteValue = note ?? alert.note ?? ''

  const patch = async (body, after) => {
    setSaving(true)
    setError('')
    try {
      const updated = await api.updateAlert(alert.id, body)
      res.setData({ ...res.data, alert: updated })
      after?.()
      refreshNotifications()
    } catch (e) {
      setError(e.message)
    } finally {
      setSaving(false)
    }
  }

  const toggle = (i, v) => patch({ checked: alert.checked.map((x, j) => (j === i ? v : x)) })

  return (
    <>
      <PageHeader title="Detail Alert">
        <Button variant="outline" onClick={() => navigate('/alerts')}>Kembali ke daftar</Button>
      </PageHeader>

      <div className="relative space-y-5 pb-8">
        {toast && (
          <div className="absolute right-8 top-4 z-20 w-72 rounded-2xl border border-slate-200 bg-surface p-4 shadow-lg">
            <p className="text-sm font-semibold">Alert ditandai ditangani</p>
          </div>
        )}

        <div className="flex items-center justify-between rounded-2xl border border-slate-200 bg-surface px-6 py-5">
          <div className="flex items-center gap-3">
            <h2 className="text-2xl font-bold">{alert.type} pada {alert.app}</h2>
            <SeverityBadge level={alert.severity} />
            <StatusBadge status={alert.status} />
          </div>
          <span className="text-sm text-slate-500">{alert.date}, {alert.time}</span>
        </div>

        <div className="grid gap-5 xl:grid-cols-[1.6fr_1fr]">
          <div className="space-y-5">
            <Card title="Ringkasan kejadian">
              <div className="grid grid-cols-2 gap-x-4 gap-y-4 sm:grid-cols-3">
                <Field label="Aplikasi">{alert.app}</Field>
                <Field label="Endpoint">{alert.endpoint}</Field>
                <Field label="Sumber IP">{alert.ip}</Field>
                <Field label="Metode integrasi">{methodLabel[method] ?? '-'}</Field>
                <Field label="Waktu">{alert.date}, {alert.time}</Field>
                <Field label="Jumlah request">{alert.requests}</Field>
              </div>
            </Card>

            <Card title="Hasil klasifikasi AI" right={<span className="text-xs text-slate-500">{alert.engine || 'Aturan cadangan'}</span>}>
              <div className="grid grid-cols-2 gap-y-4 border-b border-slate-100 pb-4 sm:grid-cols-4">
                <Field label="Jenis serangan">{alert.type}</Field>
                <div>
                  <p className="text-xs text-slate-500">Tingkat bahaya</p>
                  <div className="mt-1"><SeverityBadge level={alert.severity} /></div>
                </div>
                <Field label="Keyakinan">{alert.confidence}</Field>
                <div>
                  <p className="text-xs text-slate-500">Skor risiko</p>
                  <RiskMeter score={alert.riskScore} />
                </div>
              </div>
              <p className="mt-4 text-xs text-slate-500">Penjelasan</p>
              <p className="mt-1 text-sm">{alert.reason}</p>
            </Card>

            <Card title="Bukti log">
              <pre className="overflow-x-auto rounded-xl bg-[#18171d] p-4 font-mono text-xs leading-6 text-[#d9d6e6]">
                {alert.log.map((l, i) => (
                  <div key={i}>
                    <span className="inline-block w-20 text-[#7f979e]">{l.t}</span>
                    <span className={l.danger ? 'text-[#f87171]' : l.muted ? 'text-[#7f979e]' : ''}>{l.text}</span>
                  </div>
                ))}
              </pre>
            </Card>
          </div>

          <Card title="Panduan respons" className="flex flex-col">
            <ul className="space-y-5">
              {alert.guide.map((g, i) => (
                <li key={g.title} className="flex gap-3">
                  <Checkbox checked={alert.checked[i]} disabled={done || saving} onChange={(v) => toggle(i, v)} />
                  <div>
                    <p className={`text-sm font-semibold ${alert.checked[i] ? 'text-slate-500' : ''}`}>{g.title}</p>
                    <p className="text-xs text-slate-500">{g.desc}</p>
                  </div>
                </li>
              ))}
            </ul>

            <div className="mt-auto pt-6">
              {(done || alert.checked.some(Boolean)) && (
                <label className="mb-4 block">
                  <span className="mb-1 block text-xs font-medium">Catatan penanganan</span>
                  <textarea
                    rows={3}
                    value={noteValue}
                    disabled={done}
                    onChange={(e) => setNote(e.target.value)}
                    placeholder={`Contoh: IP ${alert.ip} diblokir di firewall dan validasi input diperbarui.`}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100 disabled:bg-slate-50"
                  />
                </label>
              )}

              {error && <p className="mb-3 text-xs text-red-600">{error}</p>}

              {done ? (
                <Button variant="success" className="w-full" disabled>Sudah ditangani</Button>
              ) : alert.status === 'Diabaikan' ? (
                <Button variant="outline" className="w-full" disabled={saving} onClick={() => patch({ status: 'Baru' })}>
                  Buka kembali alert
                </Button>
              ) : (
                <div className="space-y-2">
                  <Button className="w-full" disabled={saving} onClick={() => patch({ status: 'Ditangani', note: noteValue }, () => setToast(true))}>
                    Tandai ditangani
                  </Button>
                  <Button variant="outline" className="w-full" disabled={saving} onClick={() => patch({ status: 'Diabaikan' })}>
                    Abaikan alert
                  </Button>
                </div>
              )}
            </div>
          </Card>
        </div>
      </div>
    </>
  )
}

// Skor risiko 0-100 dari model (LLM-03) dengan bar kecil berwarna sesuai tingkat bahaya
function RiskMeter({ score = 0 }) {
  const tone = score >= 85 ? 'bg-red-600' : score >= 65 ? 'bg-orange-500' : score >= 40 ? 'bg-amber-500' : 'bg-slate-400'
  return (
    <div className="mt-1">
      <p className="text-sm font-semibold tabular-nums">{score}<span className="text-xs font-normal text-slate-500">/100</span></p>
      <div className="mt-1 h-1.5 w-24 rounded-full bg-slate-100">
        <div className={`h-full rounded-full ${tone}`} style={{ width: `${Math.max(3, score)}%` }} />
      </div>
    </div>
  )
}
