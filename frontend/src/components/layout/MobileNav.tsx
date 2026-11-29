import clsx from 'clsx'
import { LogOut, Moon, Plus, Sun } from 'lucide-react'
import type { ReactNode } from 'react'
import { NavLink, useNavigate } from 'react-router-dom'
import { useAuth, useUser } from '@/lib/auth'
import { roleLabel } from '@/lib/labels'
import { usePrefs } from '@/lib/prefs'
import { Avatar } from '../ui'

export interface BottomNavItem {
  to: string
  label: string
  icon: ReactNode
  badge?: number
  end?: boolean
  /** Marks where the raised "+" goes; it opens the full menu, whose top button is this action. */
  primary?: boolean
}

/**
 * Phone navigation: the most used screens one thumb away and a raised "+" in
 * the middle that opens the full menu (main action first). Hidden from the lg
 * breakpoint, where the sidebar is visible.
 */
export function BottomNav({ items, onMore }: { items: BottomNavItem[]; onMore: () => void }) {
  const at = items.findIndex((i) => i.primary)
  const tabs = items.filter((i) => !i.primary)
  const menuAt = at >= 0 ? at : Math.ceil(tabs.length / 2)
  const menu = (
    <button key="menu" onClick={onMore} className="flex flex-1 items-center justify-center" aria-label="תפריט ופעולות">
      <span className="flex h-12 w-12 -translate-y-3 items-center justify-center rounded-2xl bg-brand text-white shadow-pop ring-4 ring-surface dark:text-slate-900">
        <Plus className="h-6 w-6" />
      </span>
    </button>
  )
  return (
    <nav
      className="fixed inset-x-0 bottom-0 z-30 border-t border-line bg-surface/95 backdrop-blur lg:hidden"
      style={{ paddingBottom: 'env(safe-area-inset-bottom)' }}
      aria-label="ניווט ראשי"
    >
      <div className="mx-auto flex h-16 max-w-lg items-stretch">
        {tabs.slice(0, menuAt).map(tab)}
        {menu}
        {tabs.slice(menuAt).map(tab)}
      </div>
    </nav>
  )
}

function tab(i: BottomNavItem) {
  return (
    <NavLink
      key={i.to}
      to={i.to}
      end={i.end}
      className={({ isActive }) =>
        clsx(
          'relative flex flex-1 flex-col items-center justify-center gap-1 text-[11px] font-medium [&>svg]:h-5 [&>svg]:w-5',
          isActive ? 'text-brand-strong' : 'text-muted',
        )
      }
    >
      {i.icon}
      <span className="max-w-full truncate px-0.5">{i.label}</span>
      {!!i.badge && (
        <span className="absolute end-[calc(50%-20px)] top-1.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-amber-500 px-1 text-[10px] font-bold text-white">
          {i.badge}
        </span>
      )}
    </NavLink>
  )
}

/** Account block at the bottom of the phone drawer (the header has no room). */
export function DrawerAccount() {
  const user = useUser()
  const logout = useAuth((s) => s.logout)
  const nav = useNavigate()
  const { theme, toggleTheme } = usePrefs()
  if (!user) return null
  return (
    <div className="flex items-center gap-2.5 border-t border-line pt-3 lg:hidden">
      <Avatar name={user.fullName} color={user.avatarColor} size={34} />
      <div className="min-w-0 flex-1 leading-tight">
        <p className="truncate text-sm font-semibold">{user.fullName}</p>
        <p className="text-xs text-muted">{roleLabel[user.role]}</p>
      </div>
      <button onClick={toggleTheme} className="flex h-10 w-10 items-center justify-center rounded-xl text-muted hover:bg-subtle" aria-label="ערכת צבעים">
        {theme === 'dark' ? <Sun className="h-5 w-5" /> : <Moon className="h-5 w-5" />}
      </button>
      <button
        onClick={async () => {
          await logout()
          nav('/login')
        }}
        className="flex h-10 w-10 items-center justify-center rounded-xl text-muted hover:bg-subtle"
        aria-label="התנתקות"
      >
        <LogOut className="h-5 w-5" />
      </button>
    </div>
  )
}
