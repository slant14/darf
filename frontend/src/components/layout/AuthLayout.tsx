import type { ReactNode } from 'react'

import { BrandMark, LanguageToggle, ThemeToggle } from './AppShell'
import { Card, CardContent } from '@/components/ui/card'

/** Centred shell for the signed-out screens (login, signup, account status). */
export function AuthLayout({
  title,
  subtitle,
  children,
  footer,
  wide,
}: {
  title: string
  subtitle?: string
  children: ReactNode
  footer?: ReactNode
  /** Club registration asks for more than a login does, so it gets more room. */
  wide?: boolean
}) {
  return (
    <div className="relative flex min-h-screen flex-col bg-background">
      {/* A soft brand glow keeps the signed-out screens from feeling empty. */}
      <div
        aria-hidden
        className="pointer-events-none absolute inset-x-0 top-0 h-72 opacity-[0.14]"
        style={{ background: 'radial-gradient(60% 100% at 50% 0%, #22E06B 0%, transparent 70%)' }}
      />

      <header className="relative z-10 flex items-center justify-between p-4">
        <BrandMark />
        <div className="flex items-center gap-1">
          <LanguageToggle />
          <ThemeToggle />
        </div>
      </header>

      <main className="relative z-10 flex flex-1 items-center justify-center px-4 pb-16">
        <div className={wide ? 'w-full max-w-2xl space-y-4' : 'w-full max-w-md space-y-4'}>
          <div className="space-y-1 text-center">
            <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
            {subtitle && <p className="text-sm text-muted-foreground">{subtitle}</p>}
          </div>
          <Card>
            <CardContent className="p-6">{children}</CardContent>
          </Card>
          {footer && <div className="text-center text-sm text-muted-foreground">{footer}</div>}
        </div>
      </main>
    </div>
  )
}
