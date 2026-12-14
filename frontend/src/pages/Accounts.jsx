import { useState } from 'react'
import { PageHeader, ErrorBox } from '../components/Layout'
import { Button, Card, Select, Th, Td, Toggle } from '../components/ui'
import { api, useApi } from '../api'
import { useStore } from '../data/store'

// FE-01: kelola akun (Admin) dan BE-08: audit trail aktivitas pengguna.

const inputCls =
  'w-full rounded-lg border border-slate-300 bg-surface px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100'

const ROLES = [
  { value: 'Analis', label: 'Analis (pantau dan tangani alert)' },
  { value: 'Admin', label: 'Admin (akses penuh)' },
]

const resultTone = { Berhasil: 'text-green-700', Gagal: 'text-red-600', Ditolak: 'text-orange-600' }

function NewUserForm({ onDone, onCancel }) {
  const [form, setForm] = useState({ name: '', email: '', role: 'Analis', password: '' })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const set = (k) => (e) => setForm({ ...form, [k]: e.target ? e.target.value : e })

  const submit = async (e) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.createUser(form)
      onDone()
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="mb-4 rounded-xl border border-slate-200 p-4">
      <p className="mb-3 text-sm font-semibold">Akun baru</p>
      <div className="grid gap-3 sm:grid-cols-2">
        <div>
          <label className="mb-1 block text-xs font-medium">Nama</label>
          <input value={form.name} onChange={set('name')} className={inputCls} placeholder="Nama lengkap" />
        </div>
        <div>
          <label className="mb-1 block text-xs font-medium">Email</label>
          <input type="email" value={form.email} onChange={set('email')} className={inputCls} placeholder="nama@perusahaan.com" />
        </div>
        <Select label="Peran" value={form.role} onChange={set('role')} options={ROLES} />
        <div>
          <label className="mb-1 block text-xs font-medium">Password awal</label>
          <input type="password" autoComplete="new-password" value={form.password} onChange={set('password')} className={inputCls} placeholder="Minimal 8 karakter" />
        </div>
      </div>
      {error && <p className="mt-3 text-xs text-red-600">{error}</p>}
      <div className="mt-4 flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={onCancel}>Batal</Button>
        <Button type="submit" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan akun'}</Button>
      </div>
    </form>
  )
}

function UsersTab() {
  const { user: me } = useStore()
  const users = useApi(api.users, [])
  const [adding, setAdding] = useState(false)
  const [resetFor, setResetFor] = useState(null)
  const [newPw, setNewPw] = useState('')
  const [msg, setMsg] = useState({ text: '', error: false })

  const run = async (fn, okText) => {
    setMsg({ text: '', error: false })
    try {
      await fn()
      setMsg({ text: okText, error: false })
      users.reload()
    } catch (e) {
      setMsg({ text: e.message, error: true })
    }
  }

  if (users.error) return <ErrorBox message={users.error} onRetry={users.reload} />

  return (
    <Card
      title="Akun pengguna"
      right={!adding && <Button onClick={() => setAdding(true)}>+ Tambah akun</Button>}
    >
      {adding && (
        <NewUserForm
          onCancel={() => setAdding(false)}
          onDone={() => {
            setAdding(false)
            setMsg({ text: 'Akun ditambahkan.', error: false })
            users.reload()
          }}
        />
      )}
      {msg.text && <p className={`mb-3 text-xs ${msg.error ? 'text-red-600' : 'text-green-700'}`}>{msg.text}</p>}

      <div className="overflow-x-auto">
        <table className="w-full min-w-[760px]">
          <thead className="bg-slate-50">
            <tr><Th>Nama</Th><Th>Peran</Th><Th>Login terakhir</Th><Th>Aktif</Th><Th /></tr>
          </thead>
          <tbody>
            {(users.data ?? []).map((u) => {
              const self = u.email === me.email
              return (
                <tr key={u.id} className="border-t border-slate-100 align-top">
                  <Td>
                    <p className="font-semibold">{u.name}{self && <span className="ml-1.5 text-xs font-normal text-slate-500">(Anda)</span>}</p>
                    <p className="text-xs text-slate-500">{u.email}</p>
                  </Td>
                  <Td className="w-56">
                    <Select
                      value={u.role}
                      options={ROLES.map((r) => ({ value: r.value, label: r.value }))}
                      onChange={(role) => role !== u.role && run(() => api.updateUser(u.id, { role }), `Peran ${u.name} diubah menjadi ${role}.`)}
                    />
                  </Td>
                  <Td className="whitespace-nowrap text-slate-500">{u.lastLogin}</Td>
                  <Td>
                    <Toggle
                      checked={u.active}
                      disabled={self}
                      label={`Akun ${u.name} aktif`}
                      onChange={(active) => run(() => api.updateUser(u.id, { active }), `Akun ${u.name} ${active ? 'diaktifkan' : 'dinonaktifkan'}.`)}
                    />
                  </Td>
                  <Td className="whitespace-nowrap text-right">
                    {resetFor === u.id ? (
                      <span className="inline-flex items-center gap-2">
                        <input type="password" autoComplete="new-password" value={newPw} onChange={(e) => setNewPw(e.target.value)} placeholder="Password baru" className={`${inputCls} w-40`} />
                        <button
                          className="text-xs font-medium text-brand-600"
                          onClick={() => run(async () => {
                            await api.updateUser(u.id, { password: newPw })
                            setResetFor(null)
                            setNewPw('')
                          }, `Password ${u.name} direset.`)}
                        >
                          Simpan
                        </button>
                        <button className="text-xs text-slate-500" onClick={() => { setResetFor(null); setNewPw('') }}>Batal</button>
                      </span>
                    ) : (
                      <span className="inline-flex gap-3 text-xs font-medium">
                        <button className="text-brand-600" onClick={() => setResetFor(u.id)}>Reset password</button>
                        {!self && (
                          <button
                            className="text-red-600"
                            onClick={() => window.confirm(`Hapus akun ${u.name}?`) && run(() => api.deleteUser(u.id), `Akun ${u.name} dihapus.`)}
                          >
                            Hapus
                          </button>
                        )}
                      </span>
                    )}
                  </Td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </Card>
  )
}

function AuditTab() {
  const [q, setQ] = useState('')
  const [applied, setApplied] = useState('')
  const audit = useApi(() => api.audit({ q: applied }), [applied], { interval: 10000 })

  return (
    <Card
      title="Audit trail"
      right={<span className="text-xs text-slate-500">{audit.data?.total ?? 0} catatan</span>}
    >
      <form onSubmit={(e) => { e.preventDefault(); setApplied(q) }} className="mb-4 flex gap-2">
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Cari aksi, pengguna, atau IP" className={`${inputCls} max-w-sm`} />
        <Button type="submit" variant="outline">Cari</Button>
      </form>
      {audit.error && <ErrorBox message={audit.error} onRetry={audit.reload} />}
      <div className="overflow-x-auto">
        <table className="w-full min-w-[760px]">
          <thead className="bg-slate-50">
            <tr><Th>Waktu</Th><Th>Pengguna</Th><Th>Aksi</Th><Th>Objek</Th><Th>IP</Th><Th>Hasil</Th></tr>
          </thead>
          <tbody>
            {(audit.data?.items ?? []).map((e) => (
              <tr key={e.id} className="border-t border-slate-100">
                <Td className="whitespace-nowrap text-slate-500">{e.time}</Td>
                <Td>
                  <p>{e.user || '-'}</p>
                  {e.role && <p className="text-xs text-slate-500">{e.role}</p>}
                </Td>
                <Td className="font-medium">{e.action}</Td>
                <Td className="max-w-[260px] truncate text-slate-600" title={e.target}>{e.target || '-'}</Td>
                <Td className="font-mono text-xs">{e.ip}</Td>
                <Td className={`font-medium ${resultTone[e.result] ?? ''}`}>{e.result}</Td>
              </tr>
            ))}
            {audit.data && audit.data.items.length === 0 && (
              <tr><Td colSpan={6} className="py-8 text-center text-slate-500">Tidak ada catatan yang cocok.</Td></tr>
            )}
          </tbody>
        </table>
      </div>
    </Card>
  )
}

export default function Accounts() {
  const [tab, setTab] = useState('users')
  const tabs = [['users', 'Akun'], ['audit', 'Audit trail']]
  return (
    <>
      <PageHeader title="Akun dan Audit Trail" />
      <div className="mb-5 flex gap-1 rounded-xl border border-slate-200 bg-surface p-1 sm:w-fit">
        {tabs.map(([k, l]) => (
          <button
            key={k}
            onClick={() => setTab(k)}
            className={`flex-1 rounded-lg px-4 py-2 text-sm font-medium transition sm:flex-none ${tab === k ? 'bg-brand-600 text-on-brand' : 'text-slate-600 hover:text-slate-900'}`}
          >
            {l}
          </button>
        ))}
      </div>
      <div className="pb-8">{tab === 'users' ? <UsersTab /> : <AuditTab />}</div>
    </>
  )
}
