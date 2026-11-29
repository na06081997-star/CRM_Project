import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { ScrollText } from 'lucide-react'
import { useState } from 'react'
import { Badge, Button, Card, Empty, PageHeader, PageLoader, Select } from '@/components/ui'
import { api } from '@/lib/api'
import { useUser } from '@/lib/auth'
import { dateTime, ltr, money } from '@/lib/format'
import type { AuditEntry, MCPToken, User } from '@/lib/types'
import { SuperAdminOnly } from './McpPage'

const PAGE = 100

const entityLabel: Record<string, string> = {
  payment: 'תשלום',
  booking: 'הזמנה',
  request: 'בקשה',
  room: 'חדר',
  user: 'משתמש',
  customer: 'לקוח',
  task: 'משימה',
  contract: 'חוזה',
  settings: 'הגדרות',
  organization: 'ארגון',
  mcp: 'פעולת MCP',
  mcp_token: 'טוקן MCP',
  building: 'מבנה',
}

const actionLabel: Record<string, string> = {
  create: 'נוצר',
  update: 'עודכן',
  delete: 'נמחק',
  cancel: 'בוטל',
  approve: 'אושר',
  reject: 'נדחה',
  submit: 'הוגש',
  save: 'נשמר',
  attach: 'צורף קובץ',
  invite: 'הוזמן',
  resend_invitation: 'הזמנה נשלחה שוב',
  send_password_reset: 'נשלח קישור איפוס סיסמה',
  create_coordinator: 'רכז/ת נוצר/ה',
  assign: 'שויך',
  cancel_request: 'התבקש ביטול',
  logout_all: 'נותק מכל המכשירים',
  mark_signed: 'סומן כחתום',
  resend: 'נשלח שוב',
  send_contract: 'חוזה נשלח',
  report: 'דווח',
  notifications: 'הגדרות התראות עודכנו',
  opensign_signed: 'נחתם (OpenSign)',
  opensign_declined: 'נדחה (OpenSign)',
  recover_super_admin: 'שחזור מנהל תפעול',
  revoke: 'בוטל',
  denied_ip: 'נחסם (כתובת IP לא מורשית)',
  move: 'הוזז',
  sign: 'נחתם',
}

function details(a: AuditEntry): string {
  const d = a.data ?? {}
  const parts: string[] = []
  for (const k of ['title', 'name', 'user', 'reason']) if (typeof d[k] === 'string' && d[k]) parts.push(d[k] as string)
  if (typeof d.amount === 'number') parts.push(money(d.amount))
  if (typeof d.ip === 'string') parts.push(ltr(d.ip))
  if (typeof d.error === 'string') parts.push(`שגיאה: ${d.error}`)
  return parts.join(' · ')
}

/** Who did what: people in the app, and AI clients through their MCP token. */
export default function AuditPage() {
  const me = useUser()
  if (me?.role !== 'super_admin') return <SuperAdminOnly />
  return <Journal />
}

function Journal() {
  const [source, setSource] = useState('')
  const [actorId, setActorId] = useState('')
  const [mcpTokenId, setMcpTokenId] = useState('')
  const users = useQuery({
    queryKey: ['users', 'all'],
    queryFn: () => api.get<User[]>('/users'),
  })
  const tokens = useQuery({
    queryKey: ['mcp-tokens'],
    queryFn: () => api.get<MCPToken[]>('/mcp-tokens'),
  })
  const q = useInfiniteQuery({
    queryKey: ['audit-journal', source, actorId, mcpTokenId],
    queryFn: ({ pageParam }) =>
      api.get<AuditEntry[]>('/audit', {
        source: source || undefined,
        actorId: actorId || undefined,
        mcpTokenId: mcpTokenId || undefined,
        before: pageParam || undefined,
        limit: PAGE,
      }),
    initialPageParam: '',
    getNextPageParam: (last) => (last.length === PAGE ? last[last.length - 1].createdAt : undefined),
  })
  const rows = q.data?.pages.flat() ?? []

  return (
    <>
      <PageHeader title="יומן ביקורת" subtitle="כל פעולה במערכת: מי ביצע, מה, ומתי – כולל פעולות של עוזרי AI דרך MCP." />
      <div className="mb-4 grid gap-3 sm:grid-cols-3">
        <Select aria-label="מקור" value={source} onChange={(e) => setSource(e.target.value)}>
          <option value="">כל המקורות</option>
          <option value="user">משתמשים</option>
          <option value="mcp">MCP</option>
          <option value="system">מערכת</option>
        </Select>
        <Select aria-label="משתמש" value={actorId} onChange={(e) => setActorId(e.target.value)}>
          <option value="">כל המשתמשים</option>
          {(users.data ?? []).map((u) => (
            <option key={u.id} value={u.id}>
              {u.fullName}
            </option>
          ))}
        </Select>
        <Select aria-label="טוקן MCP" value={mcpTokenId} onChange={(e) => setMcpTokenId(e.target.value)}>
          <option value="">כל הטוקנים</option>
          {(tokens.data ?? []).map((t) => (
            <option key={t.id} value={t.id}>
              {t.name}
            </option>
          ))}
        </Select>
      </div>
      <Card padded={false}>
        {q.isLoading ? (
          <PageLoader />
        ) : rows.length === 0 ? (
          <Empty icon={<ScrollText />} title="אין רשומות" />
        ) : (
          <ul className="divide-y divide-line">
            {rows.map((a) => (
              <li key={a.id} className="flex flex-wrap items-start gap-x-3 gap-y-1 px-4 py-3 text-sm sm:px-5">
                <Badge tone={a.entity === 'mcp' ? 'violet' : a.action === 'delete' || a.action === 'denied_ip' ? 'red' : 'gray'}>
                  {entityLabel[a.entity] ?? a.entity}
                </Badge>
                <div className="min-w-0 flex-1">
                  <p className="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <b>{a.actorName ?? 'מערכת'}</b>
                    {a.mcpTokenName && <Badge tone="violet">{`MCP · ${a.mcpTokenName}`}</Badge>}
                    <span>{a.entity === 'mcp' ? <code dir="ltr">{a.action}</code> : (actionLabel[a.action] ?? a.action)}</span>
                  </p>
                  {details(a) && <p className="mt-0.5 break-words text-muted">{details(a)}</p>}
                  <p className="mt-0.5 text-xs text-muted">{dateTime(a.createdAt)}</p>
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>
      {q.hasNextPage && (
        <div className="mt-4 flex justify-center">
          <Button variant="secondary" loading={q.isFetchingNextPage} onClick={() => q.fetchNextPage()}>
            טעינת רשומות נוספות
          </Button>
        </div>
      )}
    </>
  )
}
