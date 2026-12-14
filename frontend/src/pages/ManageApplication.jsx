import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ErrorBox, PageHeader } from '../components/Layout'
import { Button, Card, CopyField, SeverityBadge, StatusBadge, Th, Td } from '../components/ui'
import { api, useApi } from '../api'
import { methodLabel } from '../data/constants'

const inputCls =
  'w-full rounded-lg border border-slate-300 bg-surface px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100'

function Stat({ label, value, className = '' }) {
  return (
    <div>
      <p className="text-xs text-slate-500">{label}</p>
      <p className={`mt-0.5 text-sm font-semibold ${className}`}>{value}</p>
    </div>
  )
}

export default function ManageApplication() {
  const { id } = useParams()
  return <ManageView key={id} id={id} />
}

function ManageView({ id }) {
  const navigate = useNavigate()
  const res = useApi(() => api.application(id), [id], { interval: 5000 })
  const app = res.data

  const [form, setForm] = useState(null) // diisi sekali saat data pertama datang
  const [saved, setSaved] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState('')
  const [newKey, setNewKey] = useState('')
  const [confirm, setConfirm] = useState('') // '' | 'rotate' | 'delete'

  useEffect(() => {
    if (app && !form) setForm({ name: app.name, desc: app.desc, dbHost: app.dbHost ?? '', dbTable: app.dbTable ?? '' })
  }, [app, form])

  useEffect(() => {
    if (!saved) return
    const t = setTimeout(() => setSaved(''), 3000)
    return () => clearTimeout(t)
  }, [saved])

  // Alert terbaru untuk aplikasi ini (berdasarkan nama yang sedang tersimpan)
  const alerts = useApi(() => (app ? api.alerts({ app: app.name }) : Promise.resolve(null)), [app?.name])

  const run = async (kind, fn) => {
    setBusy(kind)
    setError('')
    try {
      await fn()
    } catch (e) {
      setError(e.message)
    } finally {
      setBusy('')
      setConfirm('')
    }
  }

  if (res.error) {
    return (
      <>
        <PageHeader title="Kelola Aplikasi" />
        <div className="pb-8 text-sm text-slate-500">
          {res.error.includes('tidak ditemukan') ? (
            <>Aplikasi tidak ditemukan. <Link to="/applications" className="text-brand-600">Kembali ke daftar</Link></>
          ) : <ErrorBox message={res.error} onRetry={res.reload} />}
        </div>
      </>
    )
  }
  if (!app || !form) return <><PageHeader title="Kelola Aplikasi" /><p className="pb-8 text-sm text-slate-400">Memuat…</p></>

  const dirty =
    form.name !== app.name || form.desc !== app.desc ||
    (app.method === 'worker' && (form.dbHost !== (app.dbHost ?? '') || form.dbTable !== (app.dbTable ?? '')))

  const save = (e) => {
    e.preventDefault()
    run('save', async () => {
      const body = { name: form.name, desc: form.desc }
      if (app.method === 'worker') Object.assign(body, { dbHost: form.dbHost, dbTable: form.dbTable })
      const updated = await api.updateApplication(app.id, body)
      res.setData(updated)
      setForm({ name: updated.name, desc: updated.desc, dbHost: updated.dbHost ?? '', dbTable: updated.dbTable ?? '' })
      setSaved('Perubahan disimpan.')
    })
  }

  const testConnection = () =>
    run('test', async () => {
      res.setData(await api.testApplication(app.id))
      setSaved('Koneksi berhasil, event uji diterima.')
    })

  const rotate = () =>
    run('rotate', async () => {
      const r = await api.rotateApiKey(app.id)
      res.setData(r.application)
      setNewKey(r.apiKey)
    })

  const remove = () =>
    run('delete', async () => {
      await api.deleteApplication(app.id)
      navigate('/applications')
    })

  const endpoint = `${window.location.origin}/api/events/${app.id}`
  const alertItems = (alerts.data?.items ?? []).slice(0, 5)

  return (
    <>
      <PageHeader title="Kelola Aplikasi">
        <Button variant="outline" onClick={() => navigate('/applications')}>Kembali ke daftar</Button>
      </PageHeader>

      <div className="relative space-y-5 pb-8">
        {saved && (
          <div className="absolute right-8 top-4 z-20 w-72 rounded-2xl border border-slate-200 bg-surface p-4 shadow-lg">
            <p className="text-sm font-semibold">{saved}</p>
          </div>
        )}

        <div className="flex items-center justify-between rounded-2xl border border-slate-200 bg-surface px-6 py-5">
          <div>
            <div className="flex items-center gap-3">
              <h2 className="text-2xl font-bold">{app.name}</h2>
              <span className={`rounded-full px-2.5 py-0.5 text-xs font-medium ${app.connected ? 'bg-green-100 text-green-700' : 'bg-red-100 text-red-700'}`}>
                {app.connected ? 'Terhubung' : 'Terputus'}
              </span>
            </div>
            <p className="mt-1 text-sm text-slate-500">{app.desc} · {methodLabel[app.method]}</p>
          </div>
          <Button variant="outline" onClick={testConnection} disabled={!!busy}>
            {busy === 'test' ? 'Menguji…' : 'Uji koneksi'}
          </Button>
        </div>

        {error && <p className="rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700">{error}</p>}

        <div className="grid gap-5 xl:grid-cols-[1.6fr_1fr]">
          <div className="space-y-5">
            <form onSubmit={save}>
              <Card title="Informasi aplikasi">
                <label className="mb-1 block text-xs font-medium">Nama aplikasi</label>
                <input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} className={`${inputCls} mb-4`} />
                <label className="mb-1 block text-xs font-medium">Deskripsi</label>
                <input value={form.desc} onChange={(e) => setForm({ ...form, desc: e.target.value })} className={`${inputCls} mb-4`} />

                {app.method === 'worker' && (
                  <div className="grid grid-cols-2 gap-4">
                    <label className="block">
                      <span className="mb-1 block text-xs font-medium">Host database</span>
                      <input value={form.dbHost} onChange={(e) => setForm({ ...form, dbHost: e.target.value })} className={inputCls} />
                    </label>
                    <label className="block">
                      <span className="mb-1 block text-xs font-medium">Nama tabel audit log</span>
                      <input value={form.dbTable} onChange={(e) => setForm({ ...form, dbTable: e.target.value })} className={inputCls} />
                    </label>
                  </div>
                )}

                <div className="mt-5 flex justify-end gap-3">
                  {dirty && (
                    <Button type="button" variant="outline" onClick={() => setForm({ name: app.name, desc: app.desc, dbHost: app.dbHost ?? '', dbTable: app.dbTable ?? '' })}>
                      Batalkan
                    </Button>
                  )}
                  <Button type="submit" disabled={!dirty || !!busy}>{busy === 'save' ? 'Menyimpan…' : 'Simpan perubahan'}</Button>
                </div>
              </Card>
            </form>

            {app.method === 'webhook' && (
              <Card title="Konfigurasi Webhook / REST API">
                <label className="mb-1 block text-xs font-medium">Endpoint URL</label>
                <div className="mb-4"><CopyField value={endpoint} /></div>

                <label className="mb-1 block text-xs font-medium">API key</label>
                {newKey ? (
                  <>
                    <CopyField value={newKey} />
                    <p className="mt-1 text-xs text-orange-600">Key baru, simpan sekarang. Key ini hanya ditampilkan sekali dan key lama sudah tidak berlaku.</p>
                  </>
                ) : (
                  <div className="flex items-center rounded-lg border border-slate-300 bg-slate-50 px-3 py-2">
                    <span className="flex-1 font-mono text-xs">{app.keyPreview}</span>
                  </div>
                )}

                <div className="mt-4">
                  {confirm === 'rotate' ? (
                    <div className="flex items-center gap-3 rounded-lg bg-orange-50 px-4 py-3">
                      <p className="flex-1 text-xs text-orange-800">Aplikasi yang masih memakai key lama akan berhenti terkirim sampai key diganti. Lanjutkan?</p>
                      <Button variant="outline" onClick={() => setConfirm('')}>Batal</Button>
                      <Button onClick={rotate} disabled={!!busy}>{busy === 'rotate' ? 'Membuat…' : 'Ya, buat ulang'}</Button>
                    </div>
                  ) : (
                    <Button variant="outline" onClick={() => setConfirm('rotate')}>Buat ulang API key</Button>
                  )}
                </div>
              </Card>
            )}

            <Card title="Alert terbaru" right={<Link to="/alerts" className="text-sm font-medium text-brand-600">Lihat semua</Link>}>
              <div className="overflow-x-auto"><table className="w-full min-w-[560px]">
                <thead className="bg-slate-50">
                  <tr><Th>Waktu</Th><Th>Jenis ancaman</Th><Th>Sumber IP</Th><Th>Tingkat bahaya</Th><Th>Status</Th><Th /></tr>
                </thead>
                <tbody>
                  {alertItems.map((a) => (
                    <tr key={a.id} className="border-t border-slate-100">
                      <Td className="text-slate-500">{a.time}</Td>
                      <Td>{a.type}</Td>
                      <Td className="font-mono text-xs">{a.ip}</Td>
                      <Td><SeverityBadge level={a.severity} /></Td>
                      <Td><StatusBadge status={a.status} /></Td>
                      <Td><Link to={`/alerts/${a.id}`} className="font-medium text-brand-600">Detail</Link></Td>
                    </tr>
                  ))}
                  {alerts.data && alertItems.length === 0 && (
                    <tr><Td colSpan={6} className="py-6 text-center text-slate-500">Belum ada alert untuk aplikasi ini.</Td></tr>
                  )}
                </tbody>
              </table></div>
            </Card>
          </div>

          <div className="space-y-5">
            <Card title="Status koneksi">
              <div className="grid grid-cols-2 gap-y-4">
                <Stat label="Status" value={app.connected ? 'Terhubung' : 'Terputus'} className={app.connected ? 'text-green-700' : 'text-red-600'} />
                <Stat label="Metode integrasi" value={methodLabel[app.method]} />
                <Stat label="Event terakhir" value={app.lastEvent} />
                <Stat label="Event hari ini" value={app.eventsToday.toLocaleString('id-ID')} />
                <Stat label="Ditambahkan" value={app.createdAt || '-'} />
                <Stat label="ID aplikasi" value={<span className="font-mono text-xs">{app.id}</span>} />
              </div>
              {!app.connected && (
                <p className="mt-4 rounded-lg bg-red-50 px-3 py-2 text-xs text-red-700">
                  {app.method === 'worker'
                    ? 'Worker tidak dapat membaca tabel audit log. Periksa host database dan hak akses, lalu uji koneksi.'
                    : 'Belum ada event yang diterima. Pastikan aplikasi mengirim event ke endpoint dengan API key yang benar.'}
                </p>
              )}
            </Card>

            <Card title="Hapus aplikasi" className="border-red-200">
              <p className="mb-4 text-xs text-slate-500">
                Riwayat alert tetap tersimpan.
              </p>
              {confirm === 'delete' ? (
                <div className="space-y-2">
                  <p className="text-xs font-semibold text-red-700">Yakin ingin menghapus {app.name}?</p>
                  <div className="flex gap-2">
                    <Button variant="outline" className="flex-1" onClick={() => setConfirm('')}>Batal</Button>
                    <button
                      onClick={remove}
                      disabled={!!busy}
                      className="flex-1 rounded-lg bg-red-500 px-4 py-2 text-sm font-medium text-white hover:bg-red-500/90 disabled:opacity-60"
                    >
                      {busy === 'delete' ? 'Menghapus…' : 'Ya, hapus'}
                    </button>
                  </div>
                </div>
              ) : (
                <button onClick={() => setConfirm('delete')} className="w-full rounded-lg border border-red-300 px-4 py-2 text-sm font-medium text-red-600 hover:bg-red-50">
                  Hapus aplikasi
                </button>
              )}
            </Card>
          </div>
        </div>
      </div>
    </>
  )
}
