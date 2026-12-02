import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mockApi, renderPage } from '@/test/render'
import type { Booking } from '@/lib/types'
import { BookingsPage } from './BookingsPage'

afterEach(() => vi.unstubAllGlobals())

function booking(over: Partial<Booking> = {}): Booking {
  return {
    id: 'b-1', roomId: 'r-1', title: 'חוג', type: 'activity', status: 'confirmed',
    startsAt: '2026-12-03T16:00:00Z', endsAt: '2026-12-03T18:00:00Z', bufferMinutes: 0,
    activityId: null, coordinatorId: 'u-2', customerId: null, requestId: null, seriesId: null,
    attendees: 0, equipment: [], tablesCount: 0, chairsCount: 0, price: 0, notes: '', createdBy: null,
    createdAt: '2026-12-01T00:00:00Z', cancelRequestedAt: '2026-12-02T19:00:00Z', cancelRequestedBy: 'u-2',
    cancelRequestReason: 'חג', roomName: 'אולם 1', buildingId: 'bd-1', coordinatorName: 'רכז דמו',
    customerName: null, paidAmount: 0, ...over,
  }
}

function routes(cancels: Booking[], resolve?: (body: unknown) => void) {
  return {
    'GET /requests': [],
    'GET /bookings': (url: URL) => (url.searchParams.get('cancelRequested') === 'true' ? cancels : []),
    'POST /bookings/b-1/cancel-request/resolve': (_: URL, init?: RequestInit) => {
      resolve?.(JSON.parse(String(init?.body)))
      return null
    },
  }
}

describe('BookingsPage › cancellation requests', () => {
  it('shows how many cancellation requests wait on their tab', async () => {
    mockApi(routes([booking(), booking({ id: 'b-2' })]))
    renderPage(<BookingsPage />, { route: '/admin/bookings?tab=requests' })
    const tab = screen.getByRole('tab', { name: /בקשות ביטול/ })
    await waitFor(() => expect(within(tab).getByLabelText('2 ממתינות')).toBeInTheDocument())
  })

  it('shows no count when nothing waits', async () => {
    const { calls } = mockApi(routes([]))
    renderPage(<BookingsPage />, { route: '/admin/bookings?tab=requests' })
    await waitFor(() => expect(calls).toContain('GET /bookings'))
    expect(within(screen.getByRole('tab', { name: /בקשות ביטול/ })).queryByLabelText(/ממתינות/)).not.toBeInTheDocument()
  })

  it('highlights the request opened from a notification link', async () => {
    mockApi(routes([booking(), booking({ id: 'b-2', title: 'אחר' })]))
    renderPage(<BookingsPage />, { route: '/admin/bookings?tab=cancellations&booking=b-2' })
    const card = (await screen.findByText('אחר')).closest('article')!
    expect(card).toHaveAttribute('aria-current', 'true')
    expect(screen.getByText('חוג').closest('article')).not.toHaveAttribute('aria-current')
  })

  it('cancels one meeting of a single booking without asking', async () => {
    let sent: unknown
    mockApi(routes([booking()], (b) => (sent = b)))
    renderPage(<BookingsPage />, { route: '/admin/bookings?tab=cancellations' })
    await screen.findByText('“חג”')
    expect(screen.queryByRole('radio')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /אישור ביטול/ }))
    await waitFor(() => expect(sent).toEqual({ approve: true, note: '', scope: 'one' }))
  })

  it('asks for a recurring slot: only this meeting or the whole series', async () => {
    let sent: unknown
    mockApi(routes([booking({ seriesId: 's-1' })], (b) => (sent = b)))
    renderPage(<BookingsPage />, { route: '/admin/bookings?tab=cancellations' })
    const one = await screen.findByRole('radio', { name: /רק המפגש הזה/ })
    expect(one).toBeChecked()
    fireEvent.click(screen.getByRole('radio', { name: /כל המפגשים/ }))
    fireEvent.click(screen.getByRole('button', { name: /אישור ביטול/ }))
    await waitFor(() => expect(sent).toEqual({ approve: true, note: '', scope: 'series' }))
  })
})
