import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bot, Copy, KeyRound, MapPin, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from '@/components/toast'
import { Badge, Button, Card, Confirm, Empty, Field, IconButton, Input, Modal, PageHeader, PageLoader, Select, Textarea } from '@/components/ui'
import { api, ApiError, errorMessage } from '@/lib/api'
import { useUser } from '@/lib/auth'
import { dateTime, ltr } from '@/lib/format'
import { roleLabel } from '@/lib/labels'
import type { MCPScope, MCPToken, MCPTokenCreated, User } from '@/lib/types'

const scopeLabel: Record<MCPScope, string> = {
  read: 'קריאה בלבד',
  full: 'גישה מלאה',
}

function state(t: MCPToken): { label: string; tone: 'green' | 'red' | 'gray' } {
  if (t.revokedAt) return { label: 'בוטל', tone: 'red' }
  if (t.expiresAt && new Date(t.expiresAt) <= new Date()) return { label: 'פג תוקף', tone: 'gray' }
  return { label: 'פעיל', tone: 'green' }
}

export function SuperAdminOnly() {
  return <Empty icon={<KeyRound />} title="הדף הזה פתוח רק למנהל התפעול" />
}

/** AI clients (Claude, ChatGPT…) reach the CRM through /mcp with a token bound to a user and to IP addresses. */
export default function McpPage() {
  const me = useUser()
  if (me?.role !== 'super_admin') return <SuperAdminOnly />
  return <Tokens />
}

function Tokens() {
  const qc = useQueryClient()
  const list = useQuery({
    queryKey: ['mcp-tokens'],
    queryFn: () => api.get<MCPToken[]>('/mcp-tokens'),
  })
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<MCPToken | null>(null)
  const revoke = useMutation({
    mutationFn: (t: MCPToken) => api.del(`/mcp-tokens/${t.id}`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['mcp-tokens'] })
      toast.success('הטוקן בוטל')
      setRevoking(null)
    },
    onError: (e) => toast.error(errorMessage(e)),
  })
  const endpoint = `${window.location.origin}/mcp`

  return (
    <>
      <PageHeader
        title="גישת MCP"
        subtitle="חיבור עוזרי AI ל-CRM. כל טוקן פועל בשם משתמש, רק מכתובות IP מורשות, וכל פעולה נרשמת ביומן הביקורת."
        actions={
          <Button icon={<Plus className="h-4 w-4" />} onClick={() => setCreating(true)}>
            טוקן חדש
          </Button>
        }
      />
      <Card title="פרטי חיבור" className="mb-5">
        <dl className="grid gap-3 text-sm sm:grid-cols-[auto_1fr]">
          <dt className="text-muted">כתובת</dt>
          <dd className="min-w-0 break-all" dir="ltr">
            <code>{endpoint}</code>
          </dd>
          <dt className="text-muted">כותרת</dt>
          <dd className="min-w-0 break-all" dir="ltr">
            <code>Authorization: Bearer crmmcp_…</code>
          </dd>
        </dl>
        <p className="mt-3 text-xs text-muted">פרוטוקול MCP (Streamable HTTP). כתובת שאינה ברשימה של הטוקן מקבלת סירוב.</p>
      </Card>
      <Card padded={false} title="טוקנים">
        {list.isLoading ? (
          <PageLoader />
        ) : !list.data?.length ? (
          <Empty icon={<Bot />} title="אין עדיין טוקנים" hint="צרו טוקן כדי לחבר עוזר AI" />
        ) : (
          <ul className="divide-y divide-line">
            {list.data.map((t) => {
              const st = state(t)
              return (
                <li key={t.id} className="flex flex-wrap items-start gap-x-4 gap-y-2 px-4 py-3 sm:px-5">
                  <div className="min-w-0 flex-1 basis-full sm:basis-auto">
                    <div className="flex flex-wrap items-center gap-2">
                      <b className="text-sm">{t.name}</b>
                      <Badge tone={st.tone} dot>
                        {st.label}
                      </Badge>
                      <Badge tone={t.scope === 'full' ? 'violet' : 'gray'}>{scopeLabel[t.scope]}</Badge>
                    </div>
                    <p className="mt-1 text-sm">
                      פועל בשם <span>{t.userName}</span> <span className="text-muted">· {roleLabel[t.userRole]}</span>
                    </p>
                    <div className="mt-1 flex flex-wrap gap-1">
                      {t.allowedIps.map((ip) => (
                        <code key={ip} dir="ltr" className="rounded bg-subtle px-1.5 py-0.5 text-xs">
                          {ip}
                        </code>
                      ))}
                    </div>
                    <p className="mt-1 text-xs text-muted">
                      <span dir="ltr">{t.prefix}…</span> · נוצר {dateTime(t.createdAt)}
                      {t.expiresAt && ` · בתוקף עד ${dateTime(t.expiresAt)}`}
                      {t.lastUsedAt ? ` · שימוש אחרון ${dateTime(t.lastUsedAt)} מ-${ltr(t.lastUsedIp ?? '')}` : ' · טרם נעשה שימוש'}
                    </p>
                  </div>
                  {!t.revokedAt && (
                    <IconButton label={`ביטול טוקן ${t.name}`} onClick={() => setRevoking(t)}>
                      <Trash2 className="h-4 w-4" />
                    </IconButton>
                  )}
                </li>
              )
            })}
          </ul>
        )}
      </Card>
      <CreateDialog open={creating} onClose={() => setCreating(false)} />
      <Confirm
        open={!!revoking}
        onClose={() => setRevoking(null)}
        onConfirm={() => revoking && revoke.mutate(revoking)}
        title="ביטול טוקן"
        message={`הטוקן "${revoking?.name}" יפסיק לעבוד מיד. לא ניתן לבטל פעולה זו.`}
        confirmLabel="ביטול הטוקן"
        danger
        loading={revoke.isPending}
      />
    </>
  )
}

const emptyForm = {
  name: '',
  userId: '',
  scope: 'read' as MCPScope,
  ips: '',
  expiresInDays: 90,
}

function CreateDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const qc = useQueryClient()
  const users = useQuery({
    queryKey: ['users', 'all'],
    queryFn: () => api.get<User[]>('/users'),
    enabled: open,
  })
  const [f, setF] = useState(emptyForm)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [secret, setSecret] = useState<string | null>(null)
  const close = () => {
    setF(emptyForm)
    setErrors({})
    setSecret(null)
    setIpNote('')
    onClose()
  }
  const create = useMutation({
    mutationFn: () =>
      api.post<MCPTokenCreated>('/mcp-tokens', {
        name: f.name,
        userId: f.userId,
        scope: f.scope,
        allowedIps: f.ips.split(/[\s,]+/).filter(Boolean),
        expiresInDays: f.expiresInDays,
      }),
    onSuccess: (t) => {
      qc.invalidateQueries({ queryKey: ['mcp-tokens'] })
      setSecret(t.token)
    },
    onError: (e) => {
      if (e instanceof ApiError && e.fields) setErrors(e.fields)
      toast.error(errorMessage(e))
    },
  })

  const [ipNote, setIpNote] = useState('')
  const myIp = useMutation({
    mutationFn: () => api.get<{ ip: string }>('/mcp-tokens/my-ip'),
    onSuccess: ({ ip }) => {
      const list = f.ips.split(/[\s,]+/).filter(Boolean)
      if (list.includes(ip)) {
        setIpNote(`${ip} כבר ברשימה`)
        return
      }
      setF((cur) => ({ ...cur, ips: [...cur.ips.split(/[\s,]+/).filter(Boolean), ip].join('\n') }))
      setIpNote(`נוספה הכתובת ${ip}`)
    },
    onError: (e) => toast.error(errorMessage(e)),
  })

  if (secret)
    return (
      <Modal open={open} onClose={close} title="הטוקן נוצר" footer={<Button onClick={close}>סיום</Button>}>
        <p className="mb-3 text-sm">העתיקו את הטוקן והדביקו אותו בהגדרות עוזר ה-AI. הוא לא יוצג שוב.</p>
        <div className="flex gap-2">
          <Input readOnly value={secret} dir="ltr" aria-label="הטוקן" onFocus={(e) => e.currentTarget.select()} />
          <IconButton
            label="העתקה"
            onClick={() =>
              navigator.clipboard?.writeText(secret).then(
                () => toast.success('הועתק'),
                () => toast.error('ההעתקה נכשלה'),
              )
            }
          >
            <Copy className="h-4 w-4" />
          </IconButton>
        </div>
      </Modal>
    )

  return (
    <Modal
      open={open}
      onClose={close}
      title="טוקן MCP חדש"
      footer={
        <>
          <Button variant="secondary" onClick={close}>
            ביטול
          </Button>
          <Button onClick={() => create.mutate()} loading={create.isPending}>
            יצירה
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <Field label="שם" error={errors.name}>
          <Input aria-label="שם" value={f.name} maxLength={80} placeholder="למשל: Claude במשרד" onChange={(e) => setF({ ...f, name: e.target.value })} />
        </Field>
        <Field label="פועל בשם" error={errors.userId}>
          <Select aria-label="פועל בשם" value={f.userId} onChange={(e) => setF({ ...f, userId: e.target.value })}>
            <option value="">בחירת משתמש…</option>
            {(users.data ?? [])
              .filter((u) => u.isActive)
              .map((u) => (
                <option key={u.id} value={u.id}>
                  {u.fullName} · {roleLabel[u.role]}
                </option>
              ))}
          </Select>
        </Field>
        <p className="-mt-2 text-xs text-muted">הטוקן מקבל בדיוק את ההרשאות של המשתמש הזה.</p>
        <fieldset>
          <legend className="label">הרשאה</legend>
          <div className="flex flex-wrap gap-4 text-sm">
            {(['read', 'full'] as MCPScope[]).map((s) => (
              <label key={s} className="inline-flex items-center gap-2">
                <input type="radio" name="scope" checked={f.scope === s} onChange={() => setF({ ...f, scope: s })} />
                {scopeLabel[s]}
              </label>
            ))}
          </div>
          {errors.scope && <span className="mt-1 block text-xs text-danger">{errors.scope}</span>}
        </fieldset>
        <Field label="כתובות IP מורשות" error={errors.allowedIps}>
          <Textarea
            aria-label="כתובות IP מורשות"
            dir="ltr"
            rows={3}
            value={f.ips}
            placeholder={'203.0.113.7\n198.51.100.0/24'}
            onChange={(e) => setF({ ...f, ips: e.target.value })}
          />
        </Field>
        <div className="-mt-2 flex flex-wrap items-center justify-between gap-2">
          <p className="text-xs text-muted">כתובת או טווח CIDR בכל שורה. רק מהן הטוקן יעבוד.</p>
          <Button size="sm" variant="secondary" icon={<MapPin className="h-3.5 w-3.5" />} loading={myIp.isPending} onClick={() => myIp.mutate()}>
            הוסף את ה-IP שלי
          </Button>
        </div>
        {ipNote && (
          <p className="-mt-2 text-xs text-muted" role="status">
            {ipNote}
          </p>
        )}
        <Field label="תוקף" error={errors.expiresInDays}>
          <Select aria-label="תוקף" value={f.expiresInDays} onChange={(e) => setF({ ...f, expiresInDays: Number(e.target.value) })}>
            <option value={30}>30 יום</option>
            <option value={90}>90 יום</option>
            <option value={365}>שנה</option>
            <option value={0}>ללא תפוגה</option>
          </Select>
        </Field>
      </div>
    </Modal>
  )
}
