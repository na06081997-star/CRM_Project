import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bell, Save } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from '@/components/toast'
import { Badge, Button, Card, Input, Toggle } from '@/components/ui'
import { api, errorMessage } from '@/lib/api'
import { useCan } from '@/lib/auth'
import type { NotificationSetting } from '@/lib/types'

const groups: [string, string][] = [
  ['requests', 'בקשות'],
  ['bookings', 'הזמנות'],
  ['payments', 'תשלומים'],
  ['contracts', 'חוזים'],
  ['operations', 'תפעול'],
]

const audience: Record<string, string> = {
  managers: 'מנהלים',
  booker: 'המזמין',
  signer: 'החותם',
  reporter: 'פותח הפנייה',
  staff: 'צוות',
}

/** Which e-mail / bell notifications the instance sends. Login and signing e-mails always leave. */
export function NotificationsCard() {
  const can = useCan()
  if (!can('settings:manage')) return null
  return <NotificationsForm />
}

function NotificationsForm() {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['notification-settings'], queryFn: () => api.get<NotificationSetting[]>('/notification-settings') })
  const [list, setList] = useState<NotificationSetting[]>([])
  useEffect(() => setList(q.data ?? []), [q.data])

  const save = useMutation({
    mutationFn: (v: NotificationSetting[]) =>
      api.put<NotificationSetting[]>(
        '/notification-settings',
        v.map((n) => ({ key: n.key, enabled: n.enabled, ...(n.leadDays !== undefined && { leadDays: n.leadDays }) })),
      ),
    onSuccess: (data) => {
      qc.setQueryData(['notification-settings'], data)
      toast.success('הגדרות ההתראות נשמרו')
    },
    onError: (e) => toast.error(errorMessage(e)),
  })
  const set = (key: string, patch: Partial<NotificationSetting>) => setList((l) => l.map((n) => (n.key === key ? { ...n, ...patch } : n)))

  return (
    <Card
      title={
        <span className="flex items-center gap-2">
          <Bell className="h-4 w-4" /> התראות
        </span>
      }
      actions={
        <Button size="sm" icon={<Save className="h-3.5 w-3.5" />} loading={save.isPending} disabled={!list.length} onClick={() => save.mutate(list)}>
          שמירה
        </Button>
      }
    >
      <p className="mb-4 text-sm text-muted">
        ההתראות נשלחות באימייל ומופיעות בפעמון. קודי כניסה, הזמנות למערכת וקישורי חתימה נשלחים תמיד.
      </p>
      <div className="space-y-5">
        {groups.map(([g, title]) => {
          const items = list.filter((n) => n.group === g)
          if (!items.length) return null
          return (
            <section key={g}>
              <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-muted">{title}</h3>
              <ul className="divide-y divide-line rounded-xl border border-line">
                {items.map((n) => (
                  <li key={n.key} className="flex flex-wrap items-center gap-x-3 gap-y-2 px-3 py-2.5">
                    <div className={n.leadDays !== undefined ? 'min-w-0 basis-full sm:flex-1 sm:basis-auto' : 'min-w-0 flex-1'}>
                      <Toggle checked={n.enabled} onChange={(v) => set(n.key, { enabled: v })} label={n.label} />
                    </div>
                    {n.leadDays !== undefined && (
                      <label className="flex items-center gap-1.5 text-xs text-muted">
                        <span>ימים לפני</span>
                        <Input
                          type="number"
                          min={1}
                          max={30}
                          aria-label="ימים לפני"
                          className="h-8 w-16 text-center"
                          disabled={!n.enabled}
                          value={n.leadDays}
                          onChange={(e) => set(n.key, { leadDays: Number(e.target.value) })}
                        />
                      </label>
                    )}
                    <Badge tone="gray">{audience[n.audience] ?? n.audience}</Badge>
                  </li>
                ))}
              </ul>
            </section>
          )
        })}
      </div>
    </Card>
  )
}
