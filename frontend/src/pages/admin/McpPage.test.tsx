import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mockApi, renderPage, testUser } from '@/test/render'
import McpPage from './McpPage'

afterEach(() => vi.unstubAllGlobals())

const tokens = [
  {
    id: 't-1',
    name: 'Claude במשרד',
    userId: 'u-1',
    userName: 'מתניה כהן',
    userRole: 'super_admin',
    scope: 'full',
    prefix: 'crmmcp_AbCd',
    allowedIps: ['203.0.113.7/32'],
    createdAt: '2026-11-01T08:00:00Z',
    expiresAt: null,
    lastUsedAt: '2026-11-28T09:00:00Z',
    lastUsedIp: '203.0.113.7',
    revokedAt: null,
  },
  {
    id: 't-2',
    name: 'ישן',
    userId: 'u-2',
    userName: 'יוסף ברסי',
    userRole: 'coordinator',
    scope: 'read',
    prefix: 'crmmcp_ZzZz',
    allowedIps: ['198.51.100.0/24'],
    createdAt: '2026-10-01T08:00:00Z',
    expiresAt: null,
    lastUsedAt: null,
    lastUsedIp: null,
    revokedAt: '2026-10-10T08:00:00Z',
  },
]
const users = [testUser('super_admin', { id: 'u-1', fullName: 'מתניה כהן' }), testUser('coordinator', { id: 'u-2', fullName: 'יוסף ברסי' })]

describe('McpPage', () => {
  it('lists tokens with their user, scope, addresses and state', async () => {
    mockApi({ 'GET /mcp-tokens': tokens, 'GET /users': users })
    renderPage(<McpPage />)
    const row = (await screen.findByText('Claude במשרד')).closest('li')!
    expect(within(row).getByText('מתניה כהן')).toBeInTheDocument()
    expect(within(row).getByText('גישה מלאה')).toBeInTheDocument()
    expect(within(row).getByText('203.0.113.7/32')).toBeInTheDocument()
    const old = screen.getByText('ישן').closest('li')!
    expect(within(old).getByText('בוטל')).toBeInTheDocument()
    expect(within(old).queryByRole('button', { name: /ביטול טוקן/ })).not.toBeInTheDocument()
    expect(screen.getByText(/\/mcp$/)).toBeInTheDocument()
  })

  it('creates a token for a chosen user and shows the secret once', async () => {
    let sent: Record<string, unknown> | undefined
    mockApi({
      'GET /mcp-tokens': [],
      'GET /users': users,
      'POST /mcp-tokens': (_: URL, init?: RequestInit) => {
        sent = JSON.parse(String(init?.body))
        return {
          ...tokens[0],
          id: 't-9',
          name: 'עוזר יוסף',
          token: 'crmmcp_SECRETSECRETSECRETSECRETSECRETSECRETSEC',
        }
      },
    })
    renderPage(<McpPage />)
    fireEvent.click(await screen.findByRole('button', { name: /טוקן חדש/ }))
    fireEvent.change(screen.getByLabelText('שם'), {
      target: { value: 'עוזר יוסף' },
    })
    await screen.findByRole('option', { name: /יוסף ברסי/ })
    fireEvent.change(screen.getByLabelText('פועל בשם'), {
      target: { value: 'u-2' },
    })
    fireEvent.click(screen.getByLabelText('קריאה בלבד'))
    fireEvent.change(screen.getByLabelText('כתובות IP מורשות'), {
      target: { value: '203.0.113.7\n198.51.100.0/24' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'יצירה' }))
    await waitFor(() =>
      expect(sent).toEqual({
        name: 'עוזר יוסף',
        userId: 'u-2',
        scope: 'read',
        allowedIps: ['203.0.113.7', '198.51.100.0/24'],
        expiresInDays: 90,
      }),
    )
    expect(await screen.findByDisplayValue('crmmcp_SECRETSECRETSECRETSECRETSECRETSECRETSEC')).toBeInTheDocument()
    expect(screen.getByText(/לא יוצג שוב/)).toBeInTheDocument()
  })

  it('adds the address the server sees for this session', async () => {
    mockApi({ 'GET /mcp-tokens': [], 'GET /users': users, 'GET /mcp-tokens/my-ip': { ip: '198.51.100.23' } })
    renderPage(<McpPage />)
    fireEvent.click(await screen.findByRole('button', { name: /טוקן חדש/ }))
    const ips = screen.getByLabelText('כתובות IP מורשות') as HTMLTextAreaElement
    fireEvent.change(ips, { target: { value: '203.0.113.7' } })
    fireEvent.click(screen.getByRole('button', { name: /הוסף את ה-IP שלי/ }))
    await waitFor(() => expect(ips.value).toBe('203.0.113.7\n198.51.100.23'))
    fireEvent.click(screen.getByRole('button', { name: /הוסף את ה-IP שלי/ }))
    await waitFor(() => expect(screen.getByText(/כבר ברשימה/)).toBeInTheDocument())
    expect(ips.value).toBe('203.0.113.7\n198.51.100.23')
  })

  it('revokes a token after confirmation', async () => {
    const { calls } = mockApi({
      'GET /mcp-tokens': tokens,
      'GET /users': users,
      'DELETE /mcp-tokens/t-1': {},
    })
    renderPage(<McpPage />)
    fireEvent.click(await screen.findByRole('button', { name: 'ביטול טוקן Claude במשרד' }))
    fireEvent.click(screen.getByRole('button', { name: 'ביטול הטוקן' }))
    await waitFor(() => expect(calls).toContain('DELETE /mcp-tokens/t-1'))
  })

  it('is closed to anyone but the super administrator', () => {
    const { calls } = mockApi({})
    renderPage(<McpPage />, { role: 'admin' })
    expect(screen.getByText(/רק למנהל התפעול/)).toBeInTheDocument()
    expect(calls).toEqual([])
  })
})
