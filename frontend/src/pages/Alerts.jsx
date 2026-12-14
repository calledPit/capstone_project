import { useMemo, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { ErrorBox, PageHeader } from '../components/Layout'
import { Button, Card, Select, SeverityBadge, SortTh, StatusBadge, Th, Td } from '../components/ui'
import { api, useApi } from '../api'
import { severities, threatTypes } from '../data/constants'

const ALL_APP = 'Semua aplikasi', ALL_TYPE = 'Semua jenis', ALL_SEV = 'Semua tingkat'
const empty = { app: ALL_APP, type: ALL_TYPE, severity: ALL_SEV, range: '7 hari terakhir', q: '' }

// Nilai pembanding untuk tiap kolom yang bisa diurutkan
const sevRank = { Kritis: 4, Tinggi: 3, Sedang: 2, Rendah: 1 }
const statusRank = { Baru: 1, Ditangani: 2, Diabaikan: 3 }
const ipValue = (ip) => ip.split('.').reduce((n, part) => n * 256 + (Number(part) || 0), 0)
const sortValue = {
  time: (a) => new Date(a.createdAt).getTime(),
  app: (a) => a.app.toLowerCase(),
  type: (a) => a.type.toLowerCase(),
  endpoint: (a) => a.endpoint.toLowerCase(),
  ip: (a) => ipValue(a.ip),
  severity: (a) => sevRank[a.severity] ?? 0,
  status: (a) => statusRank[a.status] ?? 0,
}
const columns = [
  ['time', 'Waktu'], ['app', 'Aplikasi'], ['type', 'Jenis ancaman'], ['endpoint', 'Endpoint diserang'],
  ['ip', 'Sumber IP'], ['severity', 'Tingkat bahaya'], ['status', 'Status'],
]

export default function Alerts() {
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const initial = { ...empty, q: params.get('q') ?? '' } // dari kotak cari di bar atas
  const [draft, setDraft] = useState(initial)
  const [filter, setFilter] = useState(initial)
  const set = (k) => (v) => setDraft((d) => ({ ...d, [k]: v }))

  const apps = useApi(api.applications, [])
  // Filter dijalankan di backend (GET /api/alerts?app=&type=&severity=&q=)
  const list = useApi(
    () =>
      api.alerts({
        app: filter.app === ALL_APP ? '' : filter.app,
        type: filter.type === ALL_TYPE ? '' : filter.type,
        severity: filter.severity === ALL_SEV ? '' : filter.severity,
        q: filter.q.trim(),
      }),
    [filter],
    { interval: 10000 },
  )
  // Urutan bawaan: waktu terbaru di atas. Klik header kolom untuk mengubah urutan.
  const [sort, setSort] = useState({ key: 'time', dir: 'desc' })
  const onSort = (key) =>
    setSort((s) => (s.key === key ? { key, dir: s.dir === 'asc' ? 'desc' : 'asc' } : { key, dir: key === 'time' || key === 'severity' ? 'desc' : 'asc' }))
  const rows = useMemo(() => {
    const items = [...(list.data?.items ?? [])]
    const val = sortValue[sort.key]
    const sign = sort.dir === 'asc' ? 1 : -1
    // Nilai sama: tetap urut waktu terbaru agar hasil stabil
    return items.sort((a, b) => {
      const x = val(a), y = val(b)
      return (x < y ? -1 : x > y ? 1 : 0) * sign || sortValue.time(b) - sortValue.time(a)
    })
  }, [list.data, sort])

  // Klik endpoint di tabel: cari semua alert pada endpoint tersebut.
  const filterBy = (endpoint) => {
    const next = { ...draft, q: endpoint }
    setDraft(next)
    setFilter(next)
  }

  return (
    <>
      <PageHeader title="Daftar Alert">
        <Button variant="outline" onClick={() => navigate('/reports')}>Ekspor</Button>
      </PageHeader>

      <div className="space-y-5 pb-8">
        <form
          onSubmit={(e) => { e.preventDefault(); setFilter(draft) }}
          className="flex flex-wrap items-end gap-3"
        >
          <Select label="Aplikasi" value={draft.app} onChange={set('app')} options={[ALL_APP, ...(apps.data ?? []).map((a) => a.name)]} className="w-44" />
          <Select label="Jenis ancaman" value={draft.type} onChange={set('type')} options={[ALL_TYPE, ...threatTypes]} className="w-48" />
          <Select label="Tingkat bahaya" value={draft.severity} onChange={set('severity')} options={[ALL_SEV, ...severities]} className="w-40" />
          <Select label="Rentang waktu" value={draft.range} onChange={set('range')} options={['24 jam terakhir', '7 hari terakhir', '30 hari terakhir']} className="w-40" />
          <label className="block min-w-40 flex-1">
            <span className="mb-1 block text-xs text-slate-500">Cari</span>
            <input
              value={draft.q}
              onChange={(e) => set('q')(e.target.value)}
              placeholder="Kata kunci (IP, endpoint, ...)"
              className="w-full rounded-lg border border-slate-300 bg-surface px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
            />
          </label>
          <Button type="submit">Terapkan</Button>
        </form>

        {list.error ? (
          <ErrorBox message={list.error} onRetry={list.reload} />
        ) : (
          <Card>
            <div className="overflow-x-auto"><table className="w-full min-w-[760px]">
              <thead className="bg-slate-50">
                <tr>
                  {columns.map(([key, label]) => <SortTh key={key} label={label} sortKey={key} sort={sort} onSort={onSort} />)}
                  <Th />
                </tr>
              </thead>
              <tbody>
                {rows.map((a) => (
                  <tr key={a.id} className="border-t border-slate-100">
                    <Td className="text-slate-500">{a.time}</Td>
                    <Td className="font-semibold">{a.app}</Td>
                    <Td>{a.type}</Td>
                    <Td>
                      <button
                        type="button"
                        title="Tampilkan semua alert pada endpoint ini"
                        onClick={() => filterBy(a.endpoint)}
                        className="max-w-52 truncate rounded bg-slate-100 px-1.5 py-0.5 text-left font-mono text-xs text-slate-700 hover:bg-brand-100 hover:text-brand-700"
                      >
                        {a.endpoint}
                      </button>
                    </Td>
                    <Td className="font-mono text-xs">{a.ip}</Td>
                    <Td><SeverityBadge level={a.severity} /></Td>
                    <Td><StatusBadge status={a.status} /></Td>
                    <Td><Link to={`/alerts/${a.id}`} className="font-medium text-brand-600">Detail</Link></Td>
                  </tr>
                ))}
                {list.loading && !list.data && (
                  <tr><Td colSpan={8} className="py-8 text-center text-slate-400">Memuat…</Td></tr>
                )}
                {list.data && rows.length === 0 && (
                  <tr><Td colSpan={8} className="py-8 text-center text-slate-500">Tidak ada alert yang cocok dengan filter.</Td></tr>
                )}
              </tbody>
            </table></div>
            <div className="mt-4 flex items-center justify-between text-xs text-slate-500">
              <span>Menampilkan {rows.length} dari {list.data?.total ?? 0} alert</span>
              <span className="flex h-7 w-7 items-center justify-center rounded-md bg-brand-600 text-on-brand">1</span>
            </div>
          </Card>
        )}
      </div>
    </>
  )
}
