import { useEffect, useId, useRef, useState } from 'react'
import { ChevronDownIcon, CheckIcon } from './Icons'

export function CopyField({ value, display }) {
  const [copied, setCopied] = useState(false)
  return (
    <div className="flex items-center rounded-lg border border-slate-300 bg-slate-50 px-3 py-2 text-sm">
      <span className="flex-1 truncate font-mono text-xs">{display ?? value}</span>
      <button
        type="button"
        onClick={() => {
          navigator.clipboard?.writeText(value)
          setCopied(true)
          setTimeout(() => setCopied(false), 1500)
        }}
        className="ml-3 text-xs font-medium text-brand-600"
      >
        {copied ? 'Tersalin' : 'Salin'}
      </button>
    </div>
  )
}

const severityStyle = {
  Kritis: 'bg-red-100 text-red-700',
  Tinggi: 'bg-orange-100 text-orange-700',
  Sedang: 'bg-slate-100 text-slate-700',
  Rendah: 'bg-slate-100 text-slate-500',
}

export function SeverityBadge({ level }) {
  return <span className={`inline-block rounded-full px-2.5 py-0.5 text-xs font-medium ${severityStyle[level]}`}>{level}</span>
}

const statusStyle = {
  Baru: 'bg-slate-100 text-slate-700',
  Ditangani: 'bg-green-100 text-green-700',
  Diabaikan: 'bg-slate-100 text-slate-400',
}

export function StatusBadge({ status }) {
  return <span className={`inline-block rounded-full px-2.5 py-0.5 text-xs font-medium ${statusStyle[status]}`}>{status}</span>
}

export function Card({ title, right, className = '', children }) {
  return (
    <section className={`rounded-2xl border border-slate-200 bg-surface p-5 ${className}`}>
      {(title || right) && (
        <div className="mb-4 flex items-center justify-between">
          {title && <h2 className="font-semibold">{title}</h2>}
          {right}
        </div>
      )}
      {children}
    </section>
  )
}

/**
 * Dropdown kustom (pengganti <select> bawaan) dengan panel pilihan yang bisa diberi gaya.
 * API sama seperti sebelumnya: label, value, onChange(value), options (string | { value, label }).
 * Keyboard: Enter/Spasi/Panah membuka; Panah atas/bawah, Home/End, huruf awal memilih; Enter memilih; Esc menutup.
 */
export function Select({ label, value, onChange, options, className = '' }) {
  const opts = options.map((o) => (typeof o === 'string' ? { value: o, label: o } : o))
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(0)
  const rootRef = useRef(null)
  const listRef = useRef(null)
  const btnRef = useRef(null)
  const id = useId()
  const selectedIndex = Math.max(0, opts.findIndex((o) => o.value === value))
  const selected = opts[selectedIndex]

  // Tutup saat klik di luar
  useEffect(() => {
    if (!open) return
    const close = (e) => rootRef.current && !rootRef.current.contains(e.target) && setOpen(false)
    document.addEventListener('mousedown', close)
    return () => document.removeEventListener('mousedown', close)
  }, [open])

  // Jaga opsi yang disorot tetap terlihat saat bernavigasi dengan keyboard
  useEffect(() => {
    if (open) listRef.current?.children[active]?.scrollIntoView({ block: 'nearest' })
  }, [open, active])

  const openList = () => {
    setActive(selectedIndex)
    setOpen(true)
  }
  const choose = (i) => {
    onChange(opts[i].value)
    setOpen(false)
    btnRef.current?.focus()
  }

  const onKeyDown = (e) => {
    if (!open) {
      if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) {
        e.preventDefault()
        openList()
      }
      return
    }
    const last = opts.length - 1
    if (e.key === 'ArrowDown') setActive((i) => Math.min(last, i + 1))
    else if (e.key === 'ArrowUp') setActive((i) => Math.max(0, i - 1))
    else if (e.key === 'Home') setActive(0)
    else if (e.key === 'End') setActive(last)
    else if (e.key === 'Enter' || e.key === ' ') choose(active)
    else if (e.key === 'Escape' || e.key === 'Tab') {
      setOpen(false)
      if (e.key === 'Tab') return
    } else if (e.key.length === 1) {
      // Lompat ke opsi berawalan huruf yang diketik
      const ch = e.key.toLowerCase()
      const next = opts.findIndex((o, i) => i > active && o.label.toLowerCase().startsWith(ch))
      const wrap = next >= 0 ? next : opts.findIndex((o) => o.label.toLowerCase().startsWith(ch))
      if (wrap >= 0) setActive(wrap)
      return
    } else return
    e.preventDefault()
  }

  return (
    <div ref={rootRef} className={`relative block ${className}`}>
      {label && <span id={`${id}-label`} className="mb-1 block text-xs text-slate-500">{label}</span>}
      <button
        ref={btnRef}
        type="button"
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={`${id}-list`}
        aria-labelledby={label ? `${id}-label ${id}-btn` : undefined}
        aria-activedescendant={open ? `${id}-opt-${active}` : undefined}
        id={`${id}-btn`}
        onClick={() => (open ? setOpen(false) : openList())}
        onKeyDown={onKeyDown}
        className={`flex w-full items-center justify-between gap-2 rounded-xl border bg-surface py-2 pl-3 pr-2.5 text-left text-sm outline-none transition ${
          open ? 'border-brand-400 ring-2 ring-brand-100' : 'border-slate-300 hover:border-slate-400 focus-visible:border-brand-500 focus-visible:ring-2 focus-visible:ring-brand-100'
        }`}
      >
        <span className="truncate">{selected?.label}</span>
        <ChevronDownIcon className={`h-4 w-4 shrink-0 text-slate-500 transition-transform duration-200 ${open ? 'rotate-180 text-brand-500' : ''}`} />
      </button>

      {open && (
        <ul
          ref={listRef}
          id={`${id}-list`}
          role="listbox"
          aria-labelledby={label ? `${id}-label` : undefined}
          className="select-pop absolute left-0 z-50 mt-1.5 max-h-72 min-w-full overflow-auto rounded-xl border border-slate-200 bg-surface p-1.5 shadow-xl shadow-black/10"
        >
          {opts.map((o, i) => {
            const isSel = i === selectedIndex
            return (
              <li
                key={o.value}
                id={`${id}-opt-${i}`}
                role="option"
                aria-selected={isSel}
                onMouseEnter={() => setActive(i)}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => choose(i)}
                className={`flex cursor-pointer items-center justify-between gap-3 whitespace-nowrap rounded-lg px-2.5 py-2 text-sm transition-colors ${
                  i === active ? 'bg-brand-50 text-brand-700' : 'text-slate-700'
                } ${isSel ? 'font-semibold' : ''}`}
              >
                {o.label}
                <CheckIcon className={`h-3.5 w-3.5 shrink-0 text-brand-500 ${isSel ? '' : 'invisible'}`} />
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}

export function Button({ variant = 'primary', className = '', ...props }) {
  const styles = {
    primary: 'bg-brand-600 text-on-brand hover:bg-brand-700',
    success: 'bg-emerald-700 text-white hover:bg-emerald-800',
    outline: 'border border-slate-300 bg-surface text-slate-800 hover:bg-slate-50',
  }
  return (
    <button
      className={`rounded-lg px-4 py-2 text-sm font-medium transition disabled:cursor-not-allowed disabled:opacity-60 ${styles[variant]} ${className}`}
      {...props}
    />
  )
}

export function RadioCard({ checked, onChange, title, desc }) {
  return (
    <button
      type="button"
      onClick={onChange}
      className={`flex w-full items-start gap-3 rounded-xl border p-4 text-left transition ${
        checked ? 'border-brand-600 bg-brand-50 ring-1 ring-brand-600' : 'border-slate-300 bg-surface hover:border-slate-400'
      }`}
    >
      <span className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full border-2 ${checked ? 'border-brand-600' : 'border-slate-400'}`}>
        {checked && <span className="h-2.5 w-2.5 rounded-full bg-brand-600" />}
      </span>
      <span>
        <span className="block text-sm font-semibold">{title}</span>
        <span className="block text-xs text-slate-500">{desc}</span>
      </span>
    </button>
  )
}

export function Checkbox({ checked, onChange, disabled }) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`flex h-5 w-5 shrink-0 items-center justify-center rounded border-2 transition ${
        checked ? 'border-brand-600 bg-brand-600 text-on-brand' : 'border-slate-400 bg-surface'
      }`}
    >
      {checked && <CheckIcon />}
    </button>
  )
}

export function Toggle({ checked, onChange, disabled, label }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition disabled:opacity-50 ${checked ? 'bg-brand-600' : 'bg-slate-300'}`}
    >
      <span className={`inline-block h-4 w-4 rounded-full bg-surface shadow transition ${checked ? 'translate-x-4' : 'translate-x-0.5'}`} />
    </button>
  )
}

export function Th({ children, className = '' }) {
  return <th className={`px-3 py-2.5 text-left text-[11px] font-semibold uppercase tracking-wide text-slate-500 ${className}`}>{children}</th>
}

// Header kolom yang bisa diklik untuk mengurutkan. sort = { key, dir: 'asc' | 'desc' }
export function SortTh({ label, sortKey, sort, onSort, className = '' }) {
  const active = sort.key === sortKey
  const ariaSort = active ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none'
  return (
    <th aria-sort={ariaSort} className={`px-3 py-2.5 text-left ${className}`}>
      <button
        type="button"
        onClick={() => onSort(sortKey)}
        className={`group inline-flex items-center gap-1 text-[11px] font-semibold uppercase tracking-wide transition hover:text-slate-900 ${
          active ? 'text-slate-900' : 'text-slate-500'
        }`}
      >
        {label}
        <span className={`text-[10px] leading-none ${active ? 'text-brand-500' : 'text-slate-300 group-hover:text-slate-400'}`} aria-hidden="true">
          {active ? (sort.dir === 'asc' ? '▲' : '▼') : '▲▼'}
        </span>
      </button>
    </th>
  )
}

export function Td({ children, className = '', ...props }) {
  return <td className={`px-3 py-3 text-sm ${className}`} {...props}>{children}</td>
}
