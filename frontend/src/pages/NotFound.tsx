import { Link } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Compass } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { EmptyState } from '@/components/feedback'

export default function NotFoundPage() {
  const { t } = useTranslation()
  return (
    <EmptyState
      icon={<Compass className="h-5 w-5" />}
      title={t('errors.pageNotFound')}
      description={t('errors.pageNotFoundBody')}
      action={
        <Button asChild>
          <Link to="/">{t('errors.goHome')}</Link>
        </Button>
      }
    />
  )
}
