import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Navigate, Route, Routes, useSearchParams } from 'react-router-dom'
import './index.css'
import { StoreProvider } from './data/store'
import Layout, { AdminOnly } from './components/Layout'
import Login from './pages/Login'
import Dashboard from './pages/Dashboard'
import Alerts from './pages/Alerts'
import AlertDetail from './pages/AlertDetail'
import Applications from './pages/Applications'
import AddApplication from './pages/AddApplication'
import ManageApplication from './pages/ManageApplication'
import Reports from './pages/Reports'
import NotificationSettings from './pages/NotificationSettings'
import Accounts from './pages/Accounts'
import ModelAI from './pages/ModelAI'

// Pencarian baru dari bar atas memuat ulang halaman Daftar Alert dengan kata kunci tersebut
function AlertsRoute() {
  const [params] = useSearchParams()
  return <Alerts key={params.get('q') ?? ''} />
}

createRoot(document.getElementById('root')).render(
  <StrictMode>
    <StoreProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/" element={<Login />} />
          <Route element={<Layout />}>
            <Route path="/dashboard" element={<Dashboard />} />
            <Route path="/alerts" element={<AlertsRoute />} />
            <Route path="/alerts/:id" element={<AlertDetail />} />
            <Route path="/applications" element={<Applications />} />
            <Route path="/applications/new" element={<AdminOnly><AddApplication /></AdminOnly>} />
            <Route path="/applications/:id" element={<AdminOnly><ManageApplication /></AdminOnly>} />
            <Route path="/reports" element={<Reports />} />
            <Route path="/model" element={<ModelAI />} />
            <Route path="/notification-settings" element={<AdminOnly><NotificationSettings /></AdminOnly>} />
            <Route path="/accounts" element={<AdminOnly><Accounts /></AdminOnly>} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </BrowserRouter>
    </StoreProvider>
  </StrictMode>,
)
