import { useEffect, useState } from 'react'
import { ErrorBox, PageHeader } from '../components/Layout'
import { EmailSettings, TelegramSettings } from '../components/ChannelSettings'
import { useStore } from '../data/store'
import { Button, Card, Checkbox, RadioCard, Select, Th, Td, Toggle } from '../components/ui'
import { api, useApi } from '../api'
import { threatTypes } from '../data/constants'

// Konfigurasi Notifikasi (masukan usability testing P1): meneruskan alert ke Telegram / email.

const inputCls =
  'w-full rounded-lg border border-slate-300 bg-surface px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100'

const channelLabel = { telegram: 'Telegram', email: 'Email' }
const minSeverityOptions = [
  { value: 'Rendah', label: 'Semua tingkat (Rendah ke atas)' },
  { value: 'Sedang', label: 'Sedang ke atas' },
  { value: 'Tinggi', label: 'Tinggi ke atas' },
  { value: 'Kritis', label: 'Kritis saja' },
]
const minSeverityShort = { Rendah: 'Semua tingkat', Sedang: 'Sedang ke atas', Tinggi: 'Tinggi ke atas', Kritis: 'Kritis saja' }
const emptyForm = { name: '', channel: 'telegram', target: '', types: [], minSeverity: 'Tinggi', active: true }

function ChannelPill({ channel }) {
  const style = channel === 'telegram' ? 'bg-sky-100 text-sky-700' : 'bg-violet-100 text-violet-700'
  return <span className={`inline-block rounded-full px-2.5 py-0.5 text-xs font-medium ${style}`}>{channelLabel[channel]}</span>
}

function TypesSummary({ types }) {
  if (!types?.length) return <span className="text-slate-500">Semua jenis</span>
  const shown = types.slice(0, 2)
  return (
    <span className="flex flex-wrap gap-1">
      {shown.map((t) => <span key={t} className="rounded bg-slate-100 px-1.5 py-0.5 text-xs">{t}</span>)}
      {types.length > shown.length && (
        <span className="rounded bg-slate-100 px-1.5 py-0.5 text-xs text-slate-500" title={types.slice(2).join(', ')}>+{types.length - 2}</span>
      )}
    </span>
  )
}

function RecipientForm({ initial, onCancel, onSaved }) {
  const [form, setForm] = useState(initial ?? emptyForm)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const set = (k) => (v) => setForm((f) => ({ ...f, [k]: v }))
  const allTypes = form.types.length === 0

  const toggleType = (t) =>
    setForm((f) => ({ ...f, types: f.types.includes(t) ? f.types.filter((x) => x !== t) : [...f.types, t] }))

  const submit = async (e) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const body = { name: form.name, channel: form.channel, target: form.target, types: form.types, minSeverity: form.minSeverity, active: form.active }
      onSaved(initial ? await api.updateRecipient(initial.id, body) : await api.createRecipient(body))
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit}>
      <Card title={initial ? 'Ubah penerima' : 'Tambah penerima'} className="border-brand-200 ring-1 ring-brand-100">
        <div className="grid gap-5 lg:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs font-medium">Nama penerima</label>
            <input value={form.name} onChange={(e) => set('name')(e.target.value)} placeholder="Contoh: Manajer IT" className={`${inputCls} mb-4`} />

            <p className="mb-2 text-xs font-medium">Kanal</p>
            <div className="mb-4 grid grid-cols-2 gap-3">
              <RadioCard checked={form.channel === 'telegram'} onChange={() => set('channel')('telegram')} title="Telegram" desc="Pesan dari bot SiberSentri." />
              <RadioCard checked={form.channel === 'email'} onChange={() => set('channel')('email')} title="Email" desc="Dikirim ke alamat email." />
            </div>

            <label className="mb-1 block text-xs font-medium">{form.channel === 'telegram' ? 'Chat ID atau @username' : 'Alamat email'}</label>
            <input
              value={form.target}
              onChange={(e) => set('target')(e.target.value)}
              placeholder={form.channel === 'telegram' ? 'Contoh: 123456789 atau @tim_keamanan' : 'Contoh: manajer.it@perusahaan.com'}
              className={`${inputCls} font-mono`}
            />
            {form.channel === 'telegram' && (
              <p className="mt-1.5 text-xs text-slate-500">
                Penerima harus menekan <b>Start</b> pada bot terlebih dahulu.
              </p>
            )}

            <div className="mt-4 flex items-center gap-3">
              <Toggle checked={form.active} onChange={set('active')} label="Aktif" />
              <span className="text-sm">Aktif menerima notifikasi</span>
            </div>
          </div>

          <div>
            <Select label="Tingkat bahaya minimum" value={form.minSeverity} onChange={set('minSeverity')} options={minSeverityOptions} className="mb-4" />

            <p className="mb-2 text-xs font-medium">Jenis serangan yang dikirim</p>
            <label className="mb-2 flex cursor-pointer items-center gap-2.5 rounded-lg border border-slate-200 px-3 py-2">
              <Checkbox checked={allTypes} onChange={() => set('types')([])} />
              <span className="text-sm font-medium">Semua jenis serangan</span>
            </label>
            <div className="grid grid-cols-2 gap-x-4 gap-y-2 rounded-lg border border-slate-200 p-3">
              {threatTypes.map((t) => (
                <label key={t} className="flex cursor-pointer items-center gap-2.5 text-sm">
                  <Checkbox checked={form.types.includes(t)} onChange={() => toggleType(t)} />
                  {t}
                </label>
              ))}
            </div>
            <p className="mt-2 text-xs text-slate-500">Alert Kritis selalu dikirim ke semua penerima aktif.</p>
          </div>
        </div>

        {error && <p className="mt-4 rounded-lg bg-red-50 px-3 py-2 text-xs text-red-700">{error}</p>}
        <div className="mt-5 flex justify-end gap-3">
          <Button type="button" variant="outline" onClick={onCancel}>Batal</Button>
          <Button type="submit" disabled={busy}>{busy ? 'Menyimpan…' : initial ? 'Simpan perubahan' : 'Tambah penerima'}</Button>
        </div>
      </Card>
    </form>
  )
}

export default function NotificationSettings() {
  const cfg = useApi(api.notificationConfig, [], { interval: 5000 })
  const [editing, setEditing] = useState(null) // null | 'new' | recipient
  const [confirmDelete, setConfirmDelete] = useState('')
  const [busy, setBusy] = useState('')
  const [flash, setFlash] = useState(null) // { ok, text }
  const [tab, setTab] = useState('recipients') // 'recipients' | 'telegram' | 'email'
  const { user } = useStore()

  useEffect(() => {
    if (!flash) return
    const t = setTimeout(() => setFlash(null), 4000)
    return () => clearTimeout(t)
  }, [flash])

  const run = async (key, fn) => {
    setBusy(key)
    try {
      await fn()
      await cfg.reload()
    } catch (e) {
      setFlash({ ok: false, text: e.message })
    } finally {
      setBusy('')
    }
  }

  if (cfg.error && !cfg.data) {
    return <><PageHeader title="Konfigurasi Notifikasi" /><div className="pb-8"><ErrorBox message={cfg.error} onRetry={cfg.reload} /></div></>
  }
  if (!cfg.data) return <><PageHeader title="Konfigurasi Notifikasi" /><p className="pb-8 text-sm text-slate-400">Memuat…</p></>

  const { channels, recipients } = cfg.data
  const channelOn = Object.fromEntries(channels.map((c) => [c.id, c.enabled]))
  const channelLive = Object.fromEntries(channels.map((c) => [c.id, c.live]))

  const testSend = (rc) =>
    run(`test-${rc.id}`, async () => {
      const d = await api.testRecipient(rc.id)
      setFlash({
        ok: d.status !== 'Gagal',
        text: d.status === 'Terkirim' ? `Pesan uji terkirim ke ${rc.target}.`
          : d.status === 'Gagal' ? `Gagal mengirim ke ${rc.target}: ${d.detail}`
          : `Pesan uji ke ${rc.target} disimulasikan. Atur kanal ${channelLabel[rc.channel]} agar pesan benar-benar terkirim.`,
      })
    })

  return (
    <>
      <PageHeader title="Konfigurasi Notifikasi" />

      <div className="relative space-y-5 pb-8">
        {flash && (
          <div role="status" className={`fixed right-6 top-24 z-50 w-80 rounded-xl border bg-surface p-4 shadow-lg ${flash.ok ? 'border-slate-200' : 'border-red-200'}`}>
            <p className={`text-sm font-semibold ${flash.ok ? '' : 'text-red-700'}`}>{flash.text}</p>
          </div>
        )}

        <div role="tablist" aria-label="Pengaturan notifikasi" className="flex w-fit gap-1 rounded-2xl bg-slate-100 p-1 text-sm">
          {[
            ['recipients', 'Penerima'],
            ['telegram', 'Telegram'],
            ['email', 'Email (SMTP)'],
          ].map(([key, label]) => (
            <button
              key={key}
              role="tab"
              aria-selected={tab === key}
              onClick={() => setTab(key)}
              className={`flex items-center gap-2 rounded-xl px-4 py-2 transition ${
                tab === key ? 'bg-brand-600 font-semibold text-on-brand shadow-sm' : 'text-slate-500 hover:text-slate-700'
              }`}
            >
              {label}
              {key === 'recipients' && <span className={`text-xs ${tab === key ? 'opacity-70' : 'text-slate-400'}`}>{recipients.length}</span>}
            </button>
          ))}
        </div>

        {tab === 'telegram' && (
          <TelegramSettings channel={channels.find((c) => c.id === 'telegram')} onChanged={cfg.reload} setFlash={setFlash} />
        )}
        {tab === 'email' && (
          <EmailSettings channel={channels.find((c) => c.id === 'email')} onChanged={cfg.reload} setFlash={setFlash} defaultTestTo={user?.email} />
        )}

        {tab === 'recipients' && (<>
        {editing && (
          <RecipientForm
            key={editing === 'new' ? 'new' : editing.id}
            initial={editing === 'new' ? null : { ...editing, types: editing.types ?? [] }}
            onCancel={() => setEditing(null)}
            onSaved={(rc) => {
              setEditing(null)
              setFlash({ ok: true, text: `Penerima ${rc.name} disimpan.` })
              cfg.reload()
            }}
          />
        )}

        <Card
          title="Penerima notifikasi"
          right={<Button onClick={() => setEditing('new')} disabled={editing === 'new'}>Tambah penerima</Button>}
        >
          <div className="overflow-x-auto"><table className="w-full min-w-[720px]">
            <thead className="bg-slate-50">
              <tr><Th>Penerima</Th><Th>Kanal</Th><Th>Jenis serangan</Th><Th>Tingkat bahaya</Th><Th>Aktif</Th><Th /></tr>
            </thead>
            <tbody>
              {recipients.map((rc) => (
                <tr key={rc.id} className={`border-t border-slate-100 ${rc.active ? '' : 'text-slate-400'}`}>
                  <Td>
                    <p className="font-semibold">{rc.name}</p>
                    <p className="font-mono text-xs text-slate-500">{rc.target}</p>
                  </Td>
                  <Td>
                    <ChannelPill channel={rc.channel} />
                    {!channelOn[rc.channel] && <span className="mt-1 block text-[11px] text-amber-600">kanal nonaktif</span>}
                    {channelOn[rc.channel] && !channelLive[rc.channel] && <span className="mt-1 block text-[11px] text-slate-400">simulasi</span>}
                  </Td>
                  <Td><TypesSummary types={rc.types} /></Td>
                  <Td className="text-xs">{minSeverityShort[rc.minSeverity]}</Td>
                  <Td>
                    <Toggle checked={rc.active} label={`Aktifkan ${rc.name}`} disabled={busy === `act-${rc.id}`}
                      onChange={(v) => run(`act-${rc.id}`, () => api.updateRecipient(rc.id, { active: v }))} />
                  </Td>
                  <Td className="whitespace-nowrap text-right">
                    {confirmDelete === rc.id ? (
                      <span className="inline-flex items-center gap-2">
                        <span className="text-xs text-red-700">Hapus?</span>
                        <button className="text-xs font-medium text-slate-600" onClick={() => setConfirmDelete('')}>Batal</button>
                        <button className="text-xs font-semibold text-red-600"
                          onClick={() => run(`del-${rc.id}`, async () => { await api.deleteRecipient(rc.id); setConfirmDelete('') })}>
                          Ya, hapus
                        </button>
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-4 text-sm font-medium">
                        <button className="text-brand-600 disabled:text-slate-400" disabled={!!busy} onClick={() => testSend(rc)}>
                          {busy === `test-${rc.id}` ? 'Mengirim…' : 'Uji kirim'}
                        </button>
                        <button className="text-brand-600" onClick={() => setEditing(rc)}>Ubah</button>
                        <button className="text-red-600" onClick={() => setConfirmDelete(rc.id)}>Hapus</button>
                      </span>
                    )}
                  </Td>
                </tr>
              ))}
              {recipients.length === 0 && (
                <tr><Td colSpan={6} className="py-6 text-center text-slate-500">Belum ada penerima. Tambahkan penerima agar alert diteruskan.</Td></tr>
              )}
            </tbody>
          </table></div>
        </Card>
        </>)}
      </div>
    </>
  )
}
