import { fireEvent, screen } from '@testing-library/react'
import { Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mockApi, renderPage } from '@/test/render'
import { NotificationsBell } from './AdminLayout'

afterEach(() => vi.unstubAllGlobals())

function Target() {
  const loc = useLocation()
  return <p>target {loc.pathname + loc.search}</p>
}

const notifications = [
  { id: 'n-1', channel: 'email', subject: 'בקשת ביטול חדשה – חוג', body: 'רכז ביקש לבטל', status: 'sent', readAt: null, createdAt: '2026-12-02T19:00:00Z', link: '/admin/bookings?tab=cancellations&booking=b-1' },
  { id: 'n-2', channel: 'email', subject: 'הודעה ישנה', body: 'בלי קישור', status: 'sent', readAt: '2026-12-01T00:00:00Z', createdAt: '2026-12-01T00:00:00Z', link: '' },
]

describe('NotificationsBell', () => {
  it('opens the request a notification is about', async () => {
    mockApi({ 'GET /notifications': notifications, 'POST /notifications/read': null })
    renderPage(
      <Routes>
        <Route path="/" element={<NotificationsBell />} />
        <Route path="/admin/bookings" element={<Target />} />
      </Routes>,
    )
    fireEvent.click(await screen.findByRole('button', { name: 'התראות' }))
    fireEvent.click(await screen.findByRole('link', { name: /בקשת ביטול חדשה/ }))
    expect(await screen.findByText('target /admin/bookings?tab=cancellations&booking=b-1')).toBeInTheDocument()
  })

  it('keeps notifications without a link as plain text', async () => {
    mockApi({ 'GET /notifications': notifications, 'POST /notifications/read': null })
    renderPage(<NotificationsBell />)
    fireEvent.click(await screen.findByRole('button', { name: 'התראות' }))
    expect(await screen.findByText('הודעה ישנה')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /הודעה ישנה/ })).not.toBeInTheDocument()
  })
})
