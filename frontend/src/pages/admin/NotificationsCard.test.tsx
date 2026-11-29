import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mockApi, renderPage } from '@/test/render'
import { NotificationsCard } from './NotificationsCard'

afterEach(() => vi.unstubAllGlobals())

const settings = [
  { key: 'request.new', group: 'requests', label: 'בקשת הזמנה חדשה', audience: 'managers', enabled: true },
  { key: 'booking.reminder', group: 'bookings', label: 'תזכורת לפני האירוע, כולל יתרה לתשלום', audience: 'booker', enabled: true, leadDays: 2 },
  { key: 'payment.received', group: 'payments', label: 'אישור קבלת תשלום ויתרה', audience: 'booker', enabled: true },
]

describe('NotificationsCard', () => {
  it('lists every notification by group with who receives it', async () => {
    mockApi({ 'GET /notification-settings': settings })
    renderPage(<NotificationsCard />)
    expect(await screen.findByText('בקשת הזמנה חדשה')).toBeInTheDocument()
    expect(screen.getByText('בקשות')).toBeInTheDocument()
    expect(screen.getByText('תשלומים')).toBeInTheDocument()
    expect(screen.getAllByText('המזמין').length).toBe(2)
    expect(screen.getByText('מנהלים')).toBeInTheDocument()
  })

  it('saves switches and reminder lead days', async () => {
    let saved: unknown
    mockApi({
      'GET /notification-settings': settings,
      'PUT /notification-settings': (_: URL, init?: RequestInit) => {
        saved = JSON.parse(String(init?.body))
        return settings
      },
    })
    renderPage(<NotificationsCard />)
    await screen.findByText('בקשת הזמנה חדשה')
    fireEvent.click(screen.getByRole('switch', { name: 'אישור קבלת תשלום ויתרה' }))
    fireEvent.change(screen.getByLabelText('ימים לפני'), { target: { value: '5' } })
    fireEvent.click(screen.getByRole('button', { name: /שמירה/ }))
    await waitFor(() =>
      expect(saved).toEqual([
        { key: 'request.new', enabled: true },
        { key: 'booking.reminder', enabled: true, leadDays: 5 },
        { key: 'payment.received', enabled: false },
      ]),
    )
  })

  it('is hidden from roles that cannot manage settings', () => {
    const { calls } = mockApi({})
    renderPage(<NotificationsCard />, { role: 'admin', permissions: ['dashboard:view'] })
    expect(screen.queryByText('התראות')).not.toBeInTheDocument()
    expect(calls).toEqual([])
  })
})
