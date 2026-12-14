// Grafik SVG tanpa library tambahan. Warna memakai kelas Tailwind (variabel tema),
// sehingga otomatis menyesuaikan tema terang / gelap.
import { useEffect, useId, useRef, useState } from 'react'

function useWidth(min = 240) {
  const ref = useRef(null)
  const [w, setW] = useState(600)
  useEffect(() => {
    const ro = new ResizeObserver(([e]) => setW(Math.max(min, e.contentRect.width)))
    ro.observe(ref.current)
    return () => ro.disconnect()
  }, [])
  return [ref, w]
}

// Kurva halus (Catmull-Rom -> Bezier)
function smooth(pts) {
  let d = `M ${pts[0][0]} ${pts[0][1]}`
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[i - 1] || pts[i], p1 = pts[i], p2 = pts[i + 1], p3 = pts[i + 2] || p2
    const c1 = [p1[0] + (p2[0] - p0[0]) / 6, p1[1] + (p2[1] - p0[1]) / 6]
    const c2 = [p2[0] - (p3[0] - p1[0]) / 6, p2[1] - (p3[1] - p1[1]) / 6]
    d += ` C ${c1[0]} ${c1[1]}, ${c2[0]} ${c2[1]}, ${p2[0]} ${p2[1]}`
  }
  return d
}

// Batas atas sumbu Y yang "bulat" (1, 2, 2.5, 5, 10 x 10^n) agar grafik mengisi ruang
function niceMax(v) {
  const p = 10 ** Math.floor(Math.log10(v || 1))
  return [1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].map((m) => m * p).find((m) => m >= v)
}

/**
 * data: seri utama (area ungu); compare: seri kedua (garis kuning, mis. traffic anomali);
 * labels: label sumbu X per titik (string kosong = tidak ditampilkan);
 * names: [nama periode ini, nama pembanding]; unit: satuan untuk keterangan.
 */
export function AreaChart({ data, compare, labels, titles, names = ['Periode ini', 'Sebelumnya'], unit = 'event', height = 230 }) {
  const [ref, W] = useWidth()
  const [hover, setHover] = useState(null)
  const H = height, L = 40, R = 12, T = 12, B = 26
  const max = niceMax(Math.max(...data, ...(compare ?? [])) * 1.08)
  const x = (i) => L + (i / (data.length - 1)) * (W - L - R)
  const y = (v) => T + (1 - v / max) * (H - T - B)
  const pts = data.map((v, i) => [x(i), y(v)])
  const cmp = compare?.map((v, i) => [x(i), y(v)])
  const d = smooth(pts)
  const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => Math.round(max * f))
  const last = pts[pts.length - 1]

  const onMove = (e) => {
    const r = e.currentTarget.getBoundingClientRect()
    const i = Math.round(((e.clientX - r.left - L) / (W - L - R)) * (data.length - 1))
    setHover(i >= 0 && i < data.length ? i : null)
  }

  return (
    <div ref={ref} className="relative">
      <svg width={W} height={H} className="block" onMouseMove={onMove} onMouseLeave={() => setHover(null)}>
        <defs>
          <linearGradient id="area-fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0" className="[stop-color:var(--color-brand-500)]" stopOpacity="0.35" />
            <stop offset="1" className="[stop-color:var(--color-brand-500)]" stopOpacity="0" />
          </linearGradient>
        </defs>
        {ticks.map((t) => (
          <g key={t}>
            <line x1={L} x2={W - R} y1={y(t)} y2={y(t)} className="stroke-slate-200" strokeDasharray={t ? '3 5' : undefined} />
            <text x={L - 8} y={y(t) + 4} textAnchor="end" className="fill-slate-400 text-[11px]">{t >= 1000 ? `${t / 1000}rb` : t}</text>
          </g>
        ))}
        {labels.map((l, i) => l && (
          <text key={i} x={x(i)} y={H - 6} textAnchor={i === 0 ? 'start' : i === labels.length - 1 ? 'end' : 'middle'} className="fill-slate-400 text-[11px]">{l}</text>
        ))}
        <path d={`${d} L ${last[0]} ${y(0)} L ${pts[0][0]} ${y(0)} Z`} fill="url(#area-fill)" />
        {cmp && <path d={`${smooth(cmp)} L ${cmp[cmp.length - 1][0]} ${y(0)} L ${cmp[0][0]} ${y(0)} Z`} className="fill-accent" fillOpacity="0.12" />}
        {cmp && <path d={smooth(cmp)} fill="none" className="stroke-accent" strokeWidth="2.25" strokeLinecap="round" />}
        <path d={d} fill="none" className="stroke-brand-500" strokeWidth="2.5" />
        {hover == null && <circle cx={last[0]} cy={last[1]} r="5" className="fill-surface stroke-brand-500" strokeWidth="2.5" />}
        {hover != null && (
          <g>
            <line x1={x(hover)} x2={x(hover)} y1={T} y2={y(0)} className="stroke-slate-300" />
            {cmp && <circle cx={cmp[hover][0]} cy={cmp[hover][1]} r="4" className="fill-surface stroke-accent" strokeWidth="2" />}
            <circle cx={pts[hover][0]} cy={pts[hover][1]} r="5" className="fill-surface stroke-brand-500" strokeWidth="2.5" />
          </g>
        )}
      </svg>
      {hover != null && (
        <div
          className="pointer-events-none absolute top-0 z-10 rounded-xl border border-slate-200 bg-surface px-3 py-2 text-xs shadow-lg"
          style={{ left: Math.min(Math.max(x(hover) - 70, 0), W - 150), width: 150 }}
        >
          <p className="font-semibold">{titles?.[hover] ?? labels[hover] ?? ''}</p>
          <p className="mt-0.5 text-brand-600">{names[0]}: <b>{data[hover].toLocaleString('id-ID')}</b> {unit}</p>
          {compare && <p className="text-amber-600">{names[1]}: <b>{compare[hover].toLocaleString('id-ID')}</b> {unit}</p>}
        </div>
      )}
    </div>
  )
}

export function Donut({ items, label }) {
  const total = items.reduce((s, i) => s + i.count, 0)
  const r = 40, c = 2 * Math.PI * r
  let offset = 0

  return (
    <div className="flex items-center gap-5">
      <div className="relative h-32 w-32 shrink-0">
        <svg viewBox="0 0 100 100" className="h-full w-full -rotate-90">
          {items.map((it) => {
            const len = (it.count / total) * c
            const el = (
              <circle key={it.type} cx="50" cy="50" r={r} fill="none" stroke={it.color} strokeWidth="14"
                strokeDasharray={`${len - 1.5} ${c - len + 1.5}`} strokeDashoffset={-offset} />
            )
            offset += len
            return el
          })}
        </svg>
        <div className="absolute inset-0 flex flex-col items-center justify-center">
          <span className="font-display text-2xl font-semibold">{total}</span>
          <span className="text-[11px] text-slate-500">{label}</span>
        </div>
      </div>
      <ul className="min-w-0 flex-1 space-y-2.5 text-sm">
        {items.map((it) => (
          <li key={it.type} className="flex items-center justify-between gap-3">
            <span className="flex min-w-0 items-center gap-2">
              <span className="h-2.5 w-2.5 shrink-0 rounded-sm" style={{ background: it.color }} /> <span className="truncate">{it.type}</span>
            </span>
            <span className="font-semibold tabular-nums">{it.count}</span>
          </li>
        ))}
      </ul>
    </div>
  )
}

const sevFill = { Kritis: 'fill-red-600', Tinggi: 'fill-orange-500', Sedang: 'fill-amber-400', Rendah: 'fill-slate-400' }

/**
 * Line chart mini untuk kartu aplikasi.
 * points: [{ n, sev }] per jam; titik berwarna menandai jam yang memiliki alert.
 */
export function Sparkline({ points, height = 76 }) {
  const [ref, W] = useWidth(120)
  const id = useId()
  const [hover, setHover] = useState(null)
  const H = height, P = 6
  const vals = points.map((p) => p.n)
  const max = Math.max(...vals, 1) * 1.1
  const x = (i) => P + (i / (vals.length - 1)) * (W - 2 * P)
  const y = (v) => P + (1 - v / max) * (H - 2 * P)
  const pts = vals.map((v, i) => [x(i), y(v)])
  const d = smooth(pts)
  const hh = (i) => `${String(i).padStart(2, '0')}:00`

  const onMove = (e) => {
    const r = e.currentTarget.getBoundingClientRect()
    const i = Math.round(((e.clientX - r.left - P) / (W - 2 * P)) * (vals.length - 1))
    setHover(i >= 0 && i < vals.length ? i : null)
  }

  return (
    <div ref={ref} className="relative">
      <svg width={W} height={H} className="block" onMouseMove={onMove} onMouseLeave={() => setHover(null)}>
        <defs>
          <linearGradient id={`spark${id}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0" className="[stop-color:var(--color-brand-500)]" stopOpacity="0.3" />
            <stop offset="1" className="[stop-color:var(--color-brand-500)]" stopOpacity="0" />
          </linearGradient>
        </defs>
        <path d={`${d} L ${x(vals.length - 1)} ${H} L ${x(0)} ${H} Z`} fill={`url(#spark${id})`} />
        <path d={d} fill="none" className="stroke-brand-500" strokeWidth="2" />
        {hover != null && <line x1={x(hover)} x2={x(hover)} y1={0} y2={H} className="stroke-slate-300" />}
        {points.map((p, i) => p.sev && (
          <circle key={i} cx={pts[i][0]} cy={pts[i][1]} r="4" className={`${sevFill[p.sev]} stroke-surface`} strokeWidth="2" />
        ))}
      </svg>
      {hover != null && (
        <div
          className="pointer-events-none absolute -top-9 z-10 whitespace-nowrap rounded-lg border border-slate-200 bg-surface px-2 py-1 text-[11px] shadow-md"
          style={{ left: Math.min(Math.max(x(hover) - 60, 0), W - 120) }}
        >
          <b>{hh(hover)}</b> · {vals[hover]} event{points[hover].sev ? ` · alert ${points[hover].sev}` : ''}
        </div>
      )}
    </div>
  )
}
