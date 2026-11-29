import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { BottomNav } from './MobileNav'

const items = [
  { to: '/admin', label: 'בקרה', icon: <span />, end: true },
  { to: '/admin/calendar?new=1', label: 'הזמנה חדשה', icon: <span />, primary: true },
  { to: '/admin/payments', label: 'תשלומים', icon: <span /> },
]

function renderNav(list = items) {
  const onMore = vi.fn()
  render(
    <MemoryRouter>
      <BottomNav items={list} onMore={onMore} />
    </MemoryRouter>,
  )
  return onMore
}

describe('BottomNav', () => {
  it('has a single menu button: the raised "+" opens the full menu, there is no separate "עוד"', () => {
    const onMore = renderNav()
    expect(screen.queryByText('עוד')).not.toBeInTheDocument()
    const plus = screen.getByRole('button', { name: 'תפריט ופעולות' })
    fireEvent.click(plus)
    expect(onMore).toHaveBeenCalledOnce()
    expect(screen.queryByRole('link', { name: 'הזמנה חדשה' })).not.toBeInTheDocument()
  })

  it('keeps the "+" in the middle, between the other tabs', () => {
    renderNav()
    const nav = screen.getByRole('navigation', { name: 'ניווט ראשי' })
    const labels = Array.from(nav.querySelectorAll('a, button')).map((el) => el.getAttribute('aria-label') ?? el.textContent)
    expect(labels).toEqual(['בקרה', 'תפריט ופעולות', 'תשלומים'])
  })

  it('still offers the menu when the role has no main action', () => {
    const onMore = renderNav(items.filter((i) => !i.primary))
    fireEvent.click(screen.getByRole('button', { name: 'תפריט ופעולות' }))
    expect(onMore).toHaveBeenCalledOnce()
  })
})
