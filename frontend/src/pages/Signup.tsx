import { useState } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Link, useNavigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Loader2 } from 'lucide-react'

import { useAuth } from '@/auth/AuthContext'
import { AuthLayout } from '@/components/layout/AuthLayout'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/label'
import { SimpleSelect } from '@/components/ui/select'
import { useErrorMessage } from '@/components/feedback'
import { SPORTS } from '@/lib/tokens'
import type { Sport } from '@/types/api'

// Password floor mirrors the backend's 8-character minimum so the client and
// the API agree on what a valid sign-up looks like.
const schema = z.object({
  email: z.string().email(),
  password: z.string().min(8),
  name_ru: z.string().trim().min(1),
  name_en: z.string().trim().optional(),
  sport: z.enum(['soccer', 'boxing']),
})

type FormValues = z.infer<typeof schema>

export default function SignupPage() {
  const { t } = useTranslation()
  const { signup } = useAuth()
  const navigate = useNavigate()
  const toMessage = useErrorMessage()
  const [formError, setFormError] = useState<string | null>(null)

  const {
    register,
    control,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: { email: '', password: '', name_ru: '', name_en: '', sport: 'soccer' },
  })

  const onSubmit = handleSubmit(async (values) => {
    setFormError(null)
    try {
      await signup({
        email: values.email,
        password: values.password,
        name_ru: values.name_ru,
        name_en: values.name_en?.trim() ? values.name_en.trim() : null,
        sport: values.sport,
      })
      // New accounts start as `pending`, so they always land on the status screen.
      navigate('/account-status', { replace: true })
    } catch (err) {
      setFormError(toMessage(err))
    }
  })

  return (
    <AuthLayout
      title={t('auth.signupTitle')}
      subtitle={t('auth.signupSubtitle')}
      footer={
        <>
          {t('auth.haveAccount')}{' '}
          <Link to="/login" className="font-medium text-primary hover:underline">
            {t('auth.login')}
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} className="space-y-4" noValidate>
        <Field label={t('auth.email')} htmlFor="email" error={errors.email && t('auth.emailInvalid')}>
          <Input
            id="email"
            type="email"
            autoComplete="email"
            autoFocus
            aria-invalid={Boolean(errors.email)}
            {...register('email')}
          />
        </Field>

        <Field
          label={t('auth.password')}
          htmlFor="password"
          hint={t('auth.passwordHint')}
          error={errors.password && t('auth.passwordHint')}
        >
          <Input
            id="password"
            type="password"
            autoComplete="new-password"
            aria-invalid={Boolean(errors.password)}
            {...register('password')}
          />
        </Field>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field
            label={t('auth.nameRu')}
            htmlFor="name_ru"
            error={errors.name_ru && t('auth.nameRequired')}
          >
            <Input id="name_ru" aria-invalid={Boolean(errors.name_ru)} {...register('name_ru')} />
          </Field>
          <Field label={t('auth.nameEn')} htmlFor="name_en" hint={t('common.optional')}>
            <Input id="name_en" {...register('name_en')} />
          </Field>
        </div>

        <Field label={t('auth.sport')}>
          <Controller
            control={control}
            name="sport"
            render={({ field }) => (
              <SimpleSelect
                value={field.value}
                onValueChange={(v) => field.onChange(v as Sport)}
                ariaLabel={t('auth.sport')}
                options={SPORTS.map((s) => ({ value: s, label: t(`sports.${s}`) }))}
              />
            )}
          />
        </Field>

        {formError && (
          <p role="alert" className="rounded-chip bg-destructive/10 px-3 py-2 text-sm text-destructive">
            {formError}
          </p>
        )}

        <Button type="submit" className="w-full" disabled={isSubmitting}>
          {isSubmitting && <Loader2 className="h-4 w-4 animate-spin" />}
          {t('auth.signup')}
        </Button>
      </form>
    </AuthLayout>
  )
}
