import { useState } from 'react'
import { ErrorBox, PageHeader } from '../components/Layout'
import { Button, Card, RadioCard, Select, Th, Td } from '../components/ui'
import { api, downloadExport, useApi } from '../api'
import { reportPeriods, severities } from '../data/constants'

const barColor = { Kritis: 'bg-red-600', Tinggi: 'bg-orange-500', Sedang: 'bg-slate-400', Rendah: 'bg-slate-300' }
const priorityText = { Segera: 'text-red-600', Tinggi: 'text-orange-600', Sedang: 'text-amber-600', Rendah: 'text-slate-500' }
const ALL = 'Semua aplikasi'

// Pratinjau sengaja ringkas: angka utama, sebaran tingkat bahaya, dan 3 issue prioritas.
// Rincian lengkap (langkah penanganan, tabel endpoint, daftar event) ada di file yang diunduh.
function Preview({ r, kind }) {
  const detailed = kind === 'Rinci'
  const maxSev = Math.max(1, ...Object.values(r.bySeverity))
  const issues = (detailed ? r.recommendations : r.mainIssues) ?? []

  return (
    <div className="rounded-lg border border-slate-200 p-5">
      <div className="mb-4 flex justify-between border-b border-slate-100 pb-3">
        <div>
          <p className="font-semibold">SiberSentri</p>
          <p className="text-xs text-slate-500">Laporan Keamanan | Laporan {kind.toLowerCase()}</p>
        </div>
        <div className="text-right">
          <p className="text-sm font-semibold">{r.period}</p>
          <p className="text-xs text-slate-500">{r.app}</p>
        </div>
      </div>

      <div className="mb-5 grid grid-cols-1 gap-3 sm:grid-cols-3">
        {[
          ['Total event', r.totalEvents.toLocaleString('id-ID')],
          ['Total alert', r.totalAlerts],
          ['Alert Kritis', r.bySeverity.Kritis],
        ].map(([l, v]) => (
          <div key={l} className="rounded-lg border border-slate-200 p-3">
            <p className="text-xs text-slate-500">{l}</p>
            <p className="text-xl font-bold">{v}</p>
          </div>
        ))}
      </div>

      <p className="mb-2 text-sm font-semibold">Alert per tingkat bahaya</p>
      <div className="mb-5 space-y-2">
        {severities.map((s) => (
          <div key={s} className="flex items-center gap-3 text-xs">
            <span className="w-14">{s}</span>
            <div className="h-2.5 flex-1 rounded-full bg-slate-100">
              <div className={`h-full rounded-full ${barColor[s]}`} style={{ width: `${Math.max(3, (r.bySeverity[s] / maxSev) * 100)}%` }} />
            </div>
            <span className="w-8 text-right font-semibold">{r.bySeverity[s]}</span>
          </div>
        ))}
      </div>

      <p className="mb-2 text-sm font-semibold">Issue prioritas</p>
      {issues.length === 0 ? (
        <p className="text-sm text-slate-500">Tidak ada issue yang perlu ditindaklanjuti.</p>
      ) : (
        <ol className="divide-y divide-slate-100 rounded-lg border border-slate-200">
          {issues.slice(0, 3).map((it, i) => (
            <li key={it.issue + it.endpoint} className="flex items-start justify-between gap-3 px-3 py-2.5">
              <div className="min-w-0">
                <p className="text-sm font-medium">{i + 1}. {it.issue}</p>
                <p className="truncate text-xs text-slate-500">{detailed ? it.endpoint : it.app} · {it.count} kejadian</p>
              </div>
              <span className={`shrink-0 text-xs font-semibold ${priorityText[it.priority]}`}>{it.priority}</span>
            </li>
          ))}
        </ol>
      )}
    </div>
  )
}

export default function Reports() {
  const [kind, setKind] = useState('Umum')
  const [period, setPeriod] = useState(reportPeriods[0])
  const [app, setApp] = useState(ALL)
  const [format, setFormat] = useState('PDF')
  const [exporting, setExporting] = useState(false)
  const [newFile, setNewFile] = useState('')
  const [error, setError] = useState('')

  const apps = useApi(api.applications, [])
  const summary = useApi(() => api.reportSummary({ period, app }), [period, app])
  const history = useApi(api.exports, [])

  const doExport = async () => {
    setExporting(true)
    setError('')
    try {
      const e = await api.createExport({ kind, period, app, format })
      setNewFile(e.file)
      history.reload()
      await downloadExport(e.file)
    } catch (err) {
      setError(err.message)
    } finally {
      setExporting(false)
    }
  }

  return (
    <>
      <PageHeader title="Ekspor Laporan" />

      <div className="space-y-5 pb-8">
        {summary.error && <ErrorBox message={summary.error} onRetry={summary.reload} />}

        <div className="grid gap-5 xl:grid-cols-[1fr_1.6fr]">
          <Card title="Pengaturan laporan">
            <div className="mb-5 space-y-3">
              <RadioCard checked={kind === 'Umum'} onChange={() => setKind('Umum')} title="Laporan umum" desc="Ringkasan dan issue utama." />
              <RadioCard checked={kind === 'Rinci'} onChange={() => setKind('Rinci')} title="Laporan rinci" desc="Seluruh event dan rekomendasi per issue." />
            </div>
            <div className="space-y-3">
              <Select label="Periode" value={period} onChange={setPeriod} options={reportPeriods} />
              <Select label="Aplikasi" value={app} onChange={setApp} options={[ALL, ...(apps.data ?? []).map((a) => a.name)]} />
              <Select label="Format" value={format} onChange={setFormat} options={['PDF', 'CSV']} />
            </div>
            {error && <p className="mt-3 text-xs text-red-600">{error}</p>}
            <Button className="mt-5 w-full" onClick={doExport} disabled={exporting}>
              {exporting ? 'Menyiapkan laporan…' : 'Ekspor laporan'}
            </Button>
          </Card>

          <Card title="Pratinjau laporan">
            {!summary.data
              ? <div className="h-80 animate-pulse rounded bg-slate-100" />
              : <Preview r={summary.data} kind={kind} />}
          </Card>
        </div>

        <Card title="Riwayat ekspor">
          <div className="overflow-x-auto"><table className="w-full min-w-[640px]">
            <thead className="bg-slate-50"><tr><Th>Nama file</Th><Th>Jenis</Th><Th>Periode</Th><Th>Dibuat</Th><Th /></tr></thead>
            <tbody>
              {(history.data ?? []).map((h) => (
                <tr key={h.file} className={`border-t border-slate-100 ${h.file === newFile ? 'bg-green-50' : ''}`}>
                  <Td className="font-semibold">{h.file}</Td><Td>{h.kind}</Td><Td>{h.period}</Td><Td>{h.created}</Td>
                  <Td>
                    <button onClick={() => downloadExport(h.file).catch((e) => setError(e.message))} className="font-medium text-brand-600 hover:underline">Unduh</button>
                  </Td>
                </tr>
              ))}
            </tbody>
          </table></div>
        </Card>
      </div>
    </>
  )
}
