import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError, download, setSignedIn, setUnauthorizedHandler } from './api'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  setSignedIn(false)
  document.cookie = 'crm_csrf=; Max-Age=0; path=/'
})

function stubDownload(response: Response) {
  const fetchMock = vi.fn(async () => response)
  vi.stubGlobal('fetch', fetchMock)
  const created = vi.fn(() => 'blob:x')
  vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: created, revokeObjectURL: vi.fn() }))
  const saved: string[] = []
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
    saved.push(this.download)
  })
  return { fetchMock, saved }
}

describe('download', () => {
  it('sends the session cookie and the active filters, and saves under the Hebrew name chosen by the server', async () => {
    setSignedIn(true)
    const { fetchMock, saved } = stubDownload(
      new Response(new Blob(['xlsx']), {
        status: 200,
        headers: { 'Content-Disposition': `attachment; filename="bookings.xlsx"; filename*=UTF-8''${encodeURIComponent('הזמנות_2026-11-01_2026-11-30.xlsx')}` },
      }),
    )
    await download('/bookings/export.xlsx', { from: '2026-11-01', roomIds: ['r1', 'r2'], coordinatorId: undefined }, 'fallback.xlsx')

    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    expect(url).toBe('/api/bookings/export.xlsx?from=2026-11-01&roomIds=r1%2Cr2')
    expect(init.credentials).toBe('same-origin')
    expect(JSON.stringify(init.headers ?? {})).not.toContain('Bearer')
    expect(saved).toEqual(['הזמנות_2026-11-01_2026-11-30.xlsx'])
  })

  it('reports the server error in Hebrew instead of saving a broken file', async () => {
    const { saved } = stubDownload(new Response(JSON.stringify({ error: 'forbidden', message: 'אין הרשאה' }), { status: 403 }))
    await expect(download('/payments/export.xlsx', undefined, 'p.xlsx')).rejects.toBeInstanceOf(ApiError)
    expect(saved).toEqual([])
  })
})

describe('session cookie and CSRF', () => {
  const ok = () => new Response(JSON.stringify({ ok: 1 }), { status: 200 })

  it('echoes the readable CSRF cookie on changes, never a token', async () => {
    document.cookie = 'crm_csrf=abc123; path=/'
    const fetchMock = vi.fn(async () => ok())
    vi.stubGlobal('fetch', fetchMock)
    await api.post('/bookings', { title: 'x' })
    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    const headers = init.headers as Record<string, string>
    expect(headers['X-CSRF-Token']).toBe('abc123')
    expect(headers.Authorization).toBeUndefined()
    expect(init.credentials).toBe('same-origin')
  })

  it('reads need no CSRF header', async () => {
    document.cookie = 'crm_csrf=abc123; path=/'
    const fetchMock = vi.fn(async () => ok())
    vi.stubGlobal('fetch', fetchMock)
    await api.get('/rooms')
    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    expect((init.headers as Record<string, string>)['X-CSRF-Token']).toBeUndefined()
  })

  it('a 401 signs out only an open session', async () => {
    const onOut = vi.fn()
    setUnauthorizedHandler(onOut)
    vi.stubGlobal('fetch', vi.fn(async () => new Response('{}', { status: 401 })))
    await api.get('/me').catch(() => undefined)
    expect(onOut).not.toHaveBeenCalled()
    setSignedIn(true)
    await api.get('/me').catch(() => undefined)
    expect(onOut).toHaveBeenCalledOnce()
  })
})
