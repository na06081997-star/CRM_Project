import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mockApi, renderPage, testUser } from '@/test/render'
import AuditPage from './AuditPage'

afterEach(() => vi.unstubAllGlobals())

const entries = [
  {
    id: 3,
    actorId: 'u-1',
    actorName: 'מתניה כהן',
    entity: 'request',
    entityId: 'r-1',
    action: 'approve',
    data: { title: 'יום הולדת' },
    createdAt: '2026-11-28T10:00:00Z',
    mcpTokenId: 't-1',
    mcpTokenName: 'Claude במשרד',
  },
  {
    id: 2,
    actorId: 'u-1',
    actorName: 'מתניה כהן',
    entity: 'mcp',
    entityId: 't-1',
    action: 'review_request',
    data: { tool: 'review_request' },
    createdAt: '2026-11-28T10:00:00Z',
    mcpTokenId: 't-1',
    mcpTokenName: 'Claude במשרד',
  },
  {
    id: 1,
    actorId: 'u-2',
    actorName: 'שירי קאופמן',
    entity: 'booking',
    entityId: 'b-1',
    action: 'cancel',
    data: { title: 'חוג' },
    createdAt: '2026-11-27T09:00:00Z',
  },
]

describe('AuditPage', () => {
  it('shows who did what, and through which MCP token', async () => {
    mockApi({
      'GET /audit': entries,
      'GET /users': [testUser()],
      'GET /mcp-tokens': [],
    })
    renderPage(<AuditPage />)
    const viaMcp = (await screen.findByText(/יום הולדת/)).closest('li')!
    expect(within(viaMcp).getByText('מתניה כהן')).toBeInTheDocument()
    expect(within(viaMcp).getByText('MCP · Claude במשרד')).toBeInTheDocument()
    const byHand = screen.getByText(/חוג/).closest('li')!
    expect(within(byHand).getByText('שירי קאופמן')).toBeInTheDocument()
    expect(within(byHand).queryByText(/MCP/)).not.toBeInTheDocument()
  })

  it('filters by source and user', async () => {
    const queries: string[] = []
    mockApi({
      'GET /audit': (url: URL) => {
        queries.push(url.search)
        return entries
      },
      'GET /users': [testUser('admin', { id: 'u-2', fullName: 'שירי קאופמן' })],
      'GET /mcp-tokens': [],
    })
    renderPage(<AuditPage />)
    await screen.findByText(/חוג/)
    fireEvent.change(screen.getByLabelText('מקור'), {
      target: { value: 'mcp' },
    })
    await waitFor(() => expect(queries.at(-1)).toContain('source=mcp'))
    fireEvent.change(screen.getByLabelText('משתמש'), {
      target: { value: 'u-2' },
    })
    await waitFor(() => expect(queries.at(-1)).toContain('actorId=u-2'))
  })

  it('is closed to anyone but the super administrator', () => {
    const { calls } = mockApi({})
    renderPage(<AuditPage />, { role: 'admin' })
    expect(screen.getByText(/רק למנהל התפעול/)).toBeInTheDocument()
    expect(calls).toEqual([])
  })
})
