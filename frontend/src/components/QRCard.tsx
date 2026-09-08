import * as React from 'react'
import { useTranslation } from 'react-i18next'
import { Copy, Printer, RefreshCw } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { CodeStatusBadge } from '@/components/badges'
import { formatDate } from '@/lib/format'
import { cn } from '@/lib/utils'
import type { CodeWithQR, QRSymbol } from '@/types/api'

/**
 * Draws a QR symbol from the module matrix the API returns. Rendering it as SVG
 * rather than an image keeps it sharp at any print size and needs no third-party
 * encoder in the browser.
 */
export function QRSymbolSvg({
  symbol,
  size = 220,
  className,
}: {
  symbol: QRSymbol
  size?: number
  className?: string
}) {
  // Four light modules of quiet zone are required for a scanner to lock on.
  const quiet = 4
  const total = symbol.size + quiet * 2

  const rects: React.ReactNode[] = []
  symbol.modules.forEach((row, y) => {
    let runStart = -1
    for (let x = 0; x <= row.length; x++) {
      const dark = row[x] === '1'
      if (dark && runStart < 0) runStart = x
      if (!dark && runStart >= 0) {
        // Merging horizontal runs keeps the SVG small enough to print fast.
        rects.push(
          <rect
            key={`${y}-${runStart}`}
            x={runStart + quiet}
            y={y + quiet}
            width={x - runStart}
            height={1}
            fill="#000000"
            shapeRendering="crispEdges"
          />,
        )
        runStart = -1
      }
    }
  })

  return (
    <svg
      viewBox={`0 0 ${total} ${total}`}
      width={size}
      height={size}
      role="img"
      aria-label={symbol.payload}
      className={cn('rounded-chip bg-white', className)}
    >
      <rect width={total} height={total} fill="#FFFFFF" />
      {rects}
    </svg>
  )
}

/** The printable activation card a club hands to a student. */
export function QRCard({
  code,
  studentName,
  clubName,
  onReissue,
  reissuing,
}: {
  code: CodeWithQR
  studentName: string
  clubName?: string
  onReissue?: () => void
  reissuing?: boolean
}) {
  const { t, i18n } = useTranslation()
  const [copied, setCopied] = React.useState(false)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code.payload)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      /* clipboard is unavailable in some browsers/contexts; the link is visible anyway */
    }
  }

  return (
    <Card className="print-card">
      <CardContent className="flex flex-col items-center gap-4 p-6">
        <div className="flex w-full items-center justify-between gap-2 print:hidden">
          <CodeStatusBadge status={code.status} />
          <span className="text-xs text-muted-foreground">
            {t('qr.issued')}: {formatDate(code.issued_at, i18n.language)}
          </span>
        </div>

        <QRSymbolSvg symbol={code.qr} size={230} />

        <div className="space-y-1 text-center">
          <p className="text-sm font-medium">{studentName}</p>
          {clubName && <p className="text-xs text-muted-foreground">{clubName}</p>}
          <p className="font-mono text-lg font-semibold tracking-widest tabular">{code.code}</p>
          <p className="max-w-xs text-xs text-muted-foreground">{t('qr.scanHint')}</p>
        </div>

        <div className="flex flex-wrap items-center justify-center gap-2 print:hidden">
          <Button variant="outline" size="sm" onClick={() => void copy()}>
            <Copy className="h-4 w-4" />
            {copied ? t('common.copied') : t('qr.payload')}
          </Button>
          <Button variant="outline" size="sm" onClick={() => window.print()}>
            <Printer className="h-4 w-4" />
            {t('common.print')}
          </Button>
          {onReissue && (
            <Button variant="secondary" size="sm" onClick={onReissue} disabled={reissuing}>
              <RefreshCw className={cn('h-4 w-4', reissuing && 'animate-spin')} />
              {t('students.issueNew')}
            </Button>
          )}
        </div>
      </CardContent>
    </Card>
  )
}
