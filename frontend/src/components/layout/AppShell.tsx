import * as React from 'react'
import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import {
  BarChart3,
  ChevronDown,
  Film,
  LayoutDashboard,
  LogOut,
  Menu,
  Moon,
  ShieldCheck,
  Sun,
  Upload,
  UserCircle,
  Users,
  Video,
  X,
} from 'lucide-react'

import { useAuth } from '@/auth/AuthContext'
import { useTheme } from '@/lib/theme'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Avatar } from '@/components/ui/table'
import { Separator } from '@/components/ui/misc'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { VerifiedBadge } from '@/components/badges'
import { bilingual } from '@/lib/format'

type NavKey =
  | 'nav.dashboard'
  | 'nav.videos'
  | 'nav.upload'
  | 'nav.audience'
  | 'nav.profile'
  | 'nav.adminInstructors'
  | 'nav.adminVideos'
  | 'nav.adminOverview'

interface NavItem {
  to: string
  labelKey: NavKey
  icon: React.ComponentType<{ className?: string }>
  end?: boolean
}

const INSTRUCTOR_NAV: NavItem[] = [
  { to: '/', labelKey: 'nav.dashboard', icon: LayoutDashboard, end: true },
  // `end` on /videos so that /videos/new highlights Upload alone rather than
  // lighting up both entries via prefix matching.
  { to: '/videos', labelKey: 'nav.videos', icon: Film, end: true },
  { to: '/videos/new', labelKey: 'nav.upload', icon: Upload },
  { to: '/audience', labelKey: 'nav.audience', icon: Users },
  { to: '/profile', labelKey: 'nav.profile', icon: UserCircle },
]

const ADMIN_NAV: NavItem[] = [
  { to: '/admin/instructors', labelKey: 'nav.adminInstructors', icon: ShieldCheck },
  { to: '/admin/videos', labelKey: 'nav.adminVideos', icon: Video },
  { to: '/admin/overview', labelKey: 'nav.adminOverview', icon: BarChart3 },
]

function BrandMark() {
  return (
    <div className="flex items-center gap-2.5">
      <div className="brand-gradient flex h-8 w-8 items-center justify-center rounded-chip font-bold text-[#06210F]">
        Д
      </div>
      <div className="leading-tight">
        <p className="text-sm font-semibold tracking-tight">DARF</p>
        <p className="text-[11px] text-muted-foreground">ДАРФ</p>
      </div>
    </div>
  )
}

function NavSection({ items, onNavigate }: { items: NavItem[]; onNavigate?: () => void }) {
  const { t } = useTranslation()
  return (
    <nav className="space-y-1">
      {items.map(({ to, labelKey, icon: Icon, end }) => (
        <NavLink
          key={to}
          to={to}
          end={end}
          onClick={onNavigate}
          className={({ isActive }) =>
            cn(
              'flex items-center gap-3 rounded-chip px-3 py-2 text-sm font-medium transition-colors focus-ring',
              isActive
                ? 'bg-secondary text-foreground'
                : 'text-muted-foreground hover:bg-secondary/60 hover:text-foreground',
            )
          }
        >
          <Icon className="h-4 w-4 shrink-0" />
          <span className="truncate">{t(labelKey)}</span>
        </NavLink>
      ))}
    </nav>
  )
}

function LanguageToggle() {
  const { i18n, t } = useTranslation()
  const next = i18n.language.startsWith('ru') ? 'en' : 'ru'
  return (
    <Button
      variant="ghost"
      size="sm"
      onClick={() => void i18n.changeLanguage(next)}
      aria-label={t('nav.language')}
      className="w-11 font-semibold uppercase"
    >
      {next}
    </Button>
  )
}

function ThemeToggle() {
  const { theme, toggle } = useTheme()
  const { t } = useTranslation()
  return (
    <Button variant="ghost" size="icon" onClick={toggle} aria-label={t('nav.theme')}>
      {theme === 'dark' ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
    </Button>
  )
}

function UserMenu() {
  const { user, logout } = useAuth()
  const { t, i18n } = useTranslation()
  if (!user) return null

  const name = bilingual(user.name, i18n.language)

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className="flex items-center gap-2 rounded-chip px-2 py-1.5 text-sm transition-colors hover:bg-secondary focus-ring">
          <Avatar src={user.avatar_url} name={name} color={user.accent_color} size={28} />
          <span className="hidden max-w-[10rem] truncate font-medium sm:block">{name}</span>
          <ChevronDown className="hidden h-4 w-4 text-muted-foreground sm:block" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64">
        <DropdownMenuLabel>{t('auth.signedInAs')}</DropdownMenuLabel>
        <div className="flex items-center gap-2 px-2 pb-2">
          <Avatar src={user.avatar_url} name={name} color={user.accent_color} size={32} />
          <div className="min-w-0">
            <p className="flex items-center gap-1.5 truncate text-sm font-medium">
              {name}
              <VerifiedBadge verified={user.verified} />
            </p>
            <p className="truncate text-xs text-muted-foreground">{user.email}</p>
          </div>
        </div>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={() => void logout()}>
          <LogOut className="h-4 w-4" />
          {t('nav.logout')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function SidebarBody({ onNavigate }: { onNavigate?: () => void }) {
  const { user } = useAuth()
  const { t } = useTranslation()
  return (
    <div className="flex h-full flex-col gap-6 p-4">
      <BrandMark />
      <NavSection items={INSTRUCTOR_NAV} onNavigate={onNavigate} />
      {user?.role === 'admin' && (
        <div className="space-y-2">
          <Separator />
          <p className="px-3 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
            {t('nav.adminSection')}
          </p>
          <NavSection items={ADMIN_NAV} onNavigate={onNavigate} />
        </div>
      )}
      <div className="mt-auto px-3 text-[11px] text-muted-foreground">{t('common.portal')}</div>
    </div>
  )
}

/** Sidebar + topbar frame for every authenticated, active-account screen. */
export function AppShell() {
  const [mobileOpen, setMobileOpen] = React.useState(false)
  const { t } = useTranslation()
  const location = useLocation()

  // Route changes close the mobile drawer so it never hides the new page.
  React.useEffect(() => setMobileOpen(false), [location.pathname])

  return (
    <div className="min-h-screen bg-background">
      <aside className="fixed inset-y-0 left-0 hidden w-60 border-r border-border bg-card lg:block">
        <SidebarBody />
      </aside>

      {mobileOpen && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <div
            className="absolute inset-0 bg-black/60 backdrop-blur-sm"
            onClick={() => setMobileOpen(false)}
          />
          <div className="absolute inset-y-0 left-0 w-64 border-r border-border bg-card">
            <button
              className="absolute right-3 top-3 rounded-lg p-1.5 text-muted-foreground hover:bg-secondary focus-ring"
              onClick={() => setMobileOpen(false)}
              aria-label={t('common.close')}
            >
              <X className="h-4 w-4" />
            </button>
            <SidebarBody onNavigate={() => setMobileOpen(false)} />
          </div>
        </div>
      )}

      <div className="lg:pl-60">
        <header className="sticky top-0 z-30 flex h-14 items-center justify-between gap-3 border-b border-border bg-background/85 px-4 backdrop-blur">
          <div className="flex items-center gap-2">
            <Button
              variant="ghost"
              size="icon"
              className="lg:hidden"
              onClick={() => setMobileOpen(true)}
              aria-label={t('nav.menu')}
            >
              <Menu className="h-4 w-4" />
            </Button>
            <div className="lg:hidden">
              <BrandMark />
            </div>
          </div>
          <div className="flex items-center gap-1">
            <LanguageToggle />
            <ThemeToggle />
            <UserMenu />
          </div>
        </header>

        <main className="mx-auto w-full max-w-[1400px] space-y-6 p-4 sm:p-6">
          <Outlet />
        </main>
      </div>
    </div>
  )
}

export { LanguageToggle, ThemeToggle, BrandMark }
