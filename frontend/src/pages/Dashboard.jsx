import { useState } from 'react'
import { Link } from 'react-router-dom'
import { ErrorBox, PageHeader } from '../components/Layout'
import { Card } from '../components/ui'
import { AreaChart, Donut, Sparkline } from '../components/Charts'
import { api, useApi } from '../api'
import { methodLabel } from '../data/constants'
import { isAdmin, useStore } from '../data/store'

const RANGES = [
  { key: 'day', label: 'Hari' },
  { key: 'week', label: 'Minggu' },
  { key: 'month', label: 'Bulan' },
]

const fmtDay = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short' })
const fmtWeekday = new Intl.DateTimeFormat('id-ID', { weekday: 'short' })
const fmtFull = new Intl.DateTimeFormat('id-ID', { weekday: 'long', day: 'numeric', month: 'long' })

// Label sumbu X dan judul tooltip untuk tiap rentang
function axis(key, n) {
  if (key === 'day') {
    const h = (i) => `${String(i).padStart(2, '0')}:00`
    return {
      labels: Array.from({ length: n }, (_, i) => (i === n - 1 ? 'Sekarang' : i % 3 === 0 && i < n - 3 ? h(i) : '')),
      titles: Array.from({ length: n }, (_, i) => `Pukul ${h(i)}`),
    }
  }
  const days = Array.from({ length: n }, (_, i) => new Date(Date.now() - (n - 1 - i) * 86400000))
  return {
    labels: days.map((d, i) => (key === 'week' ? `${fmtWeekday.format(d)} ${d.getDate()}` : i % 5 === 4 || i === 0 ? fmtDay.format(d) : '')),
    titles: days.map((d) => fmtFull.format(d)),
  }
}


const sevOrder = { Kritis: 0, Tinggi: 1 }
// Warna teks per tingkat bahaya (dipakai di daftar Perlu tindakan)
const sevText = { Kritis: 'text-red-600', Tinggi: 'text-orange-600', Sedang: 'text-amber-600', Rendah: 'text-slate-500' }

// Kartu yang ditampilkan di dashboard: 3 aplikasi yang paling butuh perhatian
// (terputus dulu, lalu alert terbuka terbanyak, lalu event terbanyak).
const pickApps = (apps) =>
  [...apps]
    .sort((a, b) => a.connected - b.connected || b.openAlerts - a.openAlerts || b.eventsToday - a.eventsToday)
    .slice(0, 3)

function AppCard({ app }) {
  const admin = isAdmin(useStore().user)
  return (
    <div className="flex flex-col rounded-2xl border border-slate-200 bg-surface p-5">
      {/* Status koneksi cukup lewat warna nama: hijau terhubung, merah terputus */}
      <div className="min-w-0">
        <p className={`truncate font-display text-lg font-semibold ${app.connected ? 'text-green-600' : 'text-red-600'}`}
          title={app.connected ? 'Terhubung' : 'Terputus'}>
          {app.name}
          <span className="sr-only"> ({app.connected ? 'terhubung' : 'terputus'})</span>
        </p>
        <p className="text-xs text-slate-500">{methodLabel[app.method]}</p>
      </div>

      <div className="mt-4 grid grid-cols-3 gap-2 text-xs">
        <div><p className="text-slate-500">Event hari ini</p><p className="mt-0.5 text-base font-semibold tabular-nums">{app.eventsToday.toLocaleString('id-ID')}</p></div>
        <div><p className="text-slate-500">Alert terbuka</p><p className={`mt-0.5 text-base font-semibold tabular-nums ${app.openAlerts ? 'text-red-600' : ''}`}>{app.openAlerts}</p></div>
        <div><p className="text-slate-500">Event terakhir</p><p className="mt-0.5 text-base font-semibold tabular-nums">{app.lastEvent}</p></div>
      </div>

      <div className="my-4 border-t border-slate-100" />
      <p className="mb-1 text-[11px] text-slate-500">Traffic per jam hari ini</p>
      <Sparkline points={app.hours} />
      <div className="mt-1 flex justify-between text-[10px] text-slate-400"><span>00:00</span><span>12:00</span><span>23:00</span></div>

      <div className="mt-4 flex items-center justify-between text-xs">
        <span className="font-mono text-slate-400">ID {app.id}</span>
        {admin && <Link to={`/applications/${app.id}`} className="font-medium text-brand-600">Kelola</Link>}
      </div>
    </div>
  )
}

function Stat({ label, value, sub, tone = '' }) {
  return (
    <div className="rounded-2xl border border-slate-200 bg-surface p-5">
      <p className="text-xs text-slate-500">{label}</p>
      <p className={`my-1 font-display text-[34px] font-semibold leading-none tabular-nums ${tone}`}>{value}</p>
      <p className="text-xs text-slate-500">{sub}</p>
    </div>
  )
}

export default function Dashboard() {
  const [range, setRange] = useState('day')
  // Polling setiap 5 detik agar terasa near real-time
  const { alertTick } = useStore()
  const dash = useApi(api.dashboard, [alertTick], { interval: 15000 })
  const alerts = useApi(() => api.alerts(), [alertTick], { interval: 15000 })

  if (dash.error) return (<><PageHeader title="Dashboard" /><div className="pb-8"><ErrorBox message={dash.error} onRetry={dash.reload} /></div></>)

  const d = dash.data
  const s = d?.stats
  const ser = d?.series?.[range]
  const ax = ser ? axis(range, ser.normal.length) : null
  const urgent = (alerts.data?.items ?? [])
    .filter((a) => a.status === 'Baru' && a.severity in sevOrder)
    .sort((a, b) => sevOrder[a.severity] - sevOrder[b.severity])
    .slice(0, 5)

  const skeleton = (h) => <div className={`${h} animate-pulse rounded-xl bg-slate-100`} />

  return (
    <>
      <PageHeader title="Dashboard" />

      <div className="grid gap-5 pb-8 xl:grid-cols-[minmax(0,1fr)_330px]">
        {/* Kolom utama */}
        <div className="min-w-0 space-y-5">
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            {s ? (
              <>
                <Stat label="Event hari ini" value={s.totalEventsToday.toLocaleString('id-ID')} sub={s.eventsGrowth} />
                <Stat label="Alert Kritis terbuka" value={s.criticalOpen} sub="perlu segera ditangani" tone={s.criticalOpen ? 'text-red-600' : ''} />
                <Stat label="Alert Tinggi terbuka" value={s.highOpen} sub="belum ditangani" tone={s.highOpen ? 'text-orange-600' : ''} />
                <Stat label="Aplikasi terhubung" value={`${s.connected}/${s.appCount}`} sub={s.disconnected ? `${s.disconnected} terputus` : 'semua aktif'} />
              </>
            ) : Array.from({ length: 4 }, (_, i) => <div key={i}>{skeleton('h-[110px]')}</div>)}
          </div>

          <Card
            title="Traffic normal & anomali"
            right={
              <div className="flex rounded-xl bg-slate-100 p-1 text-sm" role="tablist">
                {RANGES.map((x) => (
                  <button
                    key={x.key}
                    role="tab"
                    aria-selected={range === x.key}
                    onClick={() => setRange(x.key)}
                    className={`rounded-lg px-3 py-1 transition ${range === x.key ? 'bg-surface font-semibold text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'}`}
                  >
                    {x.label}
                  </button>
                ))}
              </div>
            }
          >
            <div className="mb-3 flex flex-wrap gap-4 text-xs text-slate-500">
              <span className="flex items-center gap-1.5"><span className="h-0.5 w-5 rounded bg-brand-500" />Normal</span>
              <span className="flex items-center gap-1.5"><span className="h-0.5 w-5 rounded bg-accent" />Anomali (terdeteksi serangan)</span>
              <span className="ml-auto">{range === 'day' ? 'Event per jam' : 'Event per hari'}</span>
            </div>
            {ser ? <AreaChart key={range} data={ser.normal} compare={ser.anomaly} labels={ax.labels} titles={ax.titles} names={['Normal', 'Anomali']} /> : skeleton('h-[230px]')}
          </Card>

          <section>
            <div className="mb-3 flex flex-wrap items-end justify-between gap-2">
              <h2 className="text-2xl font-semibold">Aplikasi terpantau</h2>
              <div className="flex flex-wrap items-center gap-3 text-[11px] text-slate-500">
                <span>Titik pada garis = alert:</span>
                <span className="flex items-center gap-1"><span className="h-2.5 w-2.5 rounded-full bg-red-600" />Kritis</span>
                <span className="flex items-center gap-1"><span className="h-2.5 w-2.5 rounded-full bg-orange-500" />Tinggi</span>
                <span className="flex items-center gap-1"><span className="h-2.5 w-2.5 rounded-full bg-amber-400" />Sedang</span>
                <span className="flex items-center gap-1"><span className="h-2.5 w-2.5 rounded-full bg-slate-400" />Rendah</span>
                <Link to="/applications" className="ml-2 text-sm font-medium text-brand-600">Semua aplikasi</Link>
              </div>
            </div>
            <div className="grid gap-4 lg:grid-cols-3">
              {d ? pickApps(d.apps).map((a) => <AppCard key={a.id} app={a} />) : Array.from({ length: 3 }, (_, i) => <div key={i}>{skeleton('h-60')}</div>)}
            </div>
          </section>
        </div>

        {/* Kolom kanan */}
        <aside className="min-w-0 space-y-5">
          <Card title="Perlu tindakan" right={<Link to="/alerts" className="text-sm font-medium text-brand-600">Semua alert</Link>}>
            <div className="space-y-2">
              {urgent.map((a) => (
                <Link key={a.id} to={`/alerts/${a.id}`} className="block rounded-xl border border-slate-200 p-3 transition hover:border-brand-300 hover:bg-brand-50">
                  {/* Tanpa pill: tingkat bahaya ditunjukkan lewat warna nama serangan */}
                  <div className="flex items-baseline justify-between gap-2">
                    <p className={`text-[15px] font-semibold ${sevText[a.severity]}`} title={`Tingkat bahaya: ${a.severity}`}>
                      {a.type}
                      <span className="sr-only"> (tingkat bahaya {a.severity})</span>
                    </p>
                    <span className="shrink-0 text-xs tabular-nums text-slate-400">{a.time}</span>
                  </div>
                  <p className="truncate text-xs text-slate-500">{a.app} · <span className="font-mono">{a.endpoint}</span></p>
                </Link>
              ))}
              {alerts.data && urgent.length === 0 && <p className="py-4 text-center text-sm text-slate-500">Tidak ada alert Kritis atau Tinggi yang terbuka.</p>}
              {!alerts.data && skeleton('h-40')}
            </div>
          </Card>

          <Card title="Klasifikasi serangan">
            {d ? <Donut items={d.classification} label="alert 24 jam" /> : skeleton('h-32')}
          </Card>

          {/* Kartu sorotan */}
          <Link to="/reports" className="relative block overflow-hidden rounded-3xl bg-gradient-to-br from-[#b794f6] via-[#d8a7e8] to-[#f7c873] p-6 text-[#160f24]">
            <svg className="absolute -right-6 -top-6 h-40 w-40 opacity-20" viewBox="0 0 100 100" aria-hidden="true">
              <path d="M50 4 90 27v46L50 96 10 73V27z" fill="none" stroke="#160f24" strokeWidth="6" />
              <path d="M50 22 74 36v28L50 78 26 64V36z" fill="none" stroke="#160f24" strokeWidth="6" />
            </svg>
            <p className="relative text-sm text-[#160f24]/75">Alert bulan ini</p>
            <p className="relative mt-1 font-display text-6xl font-semibold leading-none tabular-nums">{s ? s.alertsThisMonth : '–'}</p>
            <p className="relative mt-3 text-sm text-[#160f24]/75">1 – 19 Nov 2026 · lihat laporan lengkap</p>
          </Link>
        </aside>
      </div>
    </>
  )
}
