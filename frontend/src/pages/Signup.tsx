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
import { Field, Label } from '@/components/ui/label'
import { SimpleSelect } from '@/components/ui/select'
import { useErrorMessage } from '@/components/feedback'
import { ColorPicker } from '@/components/ColorPicker'
import { DEFAULT_CLUB_COLORS } from '@/lib/tokens'
import { money } from '@/lib/format'
import type { BillingPlan } from '@/types/api'

// Password floor mirrors the backend's 8-character minimum so the client and
// the API agree on what a valid sign-up looks like.
const schema = z.object({
  club_name: z.string().trim().min(1),
  city: z.string().trim().optional(),
  plan: z.enum(['monthly', 'yearly']),
  primary_color: z.string().regex(/^#[0-9a-fA-F]{6}$/),
  secondary_color: z.string().regex(/^#[0-9a-fA-F]{6}$/),
  name: z.string().trim().min(1),
  email: z.string().email(),
  password: z.string().min(8),
})

type FormValues = z.infer<typeof schema>

/** Plan quotas and prices, mirroring `internal/billing`. */
const PLAN_FACTS: Record<BillingPlan, { quota: number; unit: number }> = {
  monthly: { quota: 15, unit: 500 },
  yearly: { quota: 100, unit: 400 },
}

export default function SignupPage() {
  const { t } = useTranslation()
  const { signup } = useAuth()
  const navigate = useNavigate()
  const toMessage = useErrorMessage()
  const [formError, setFormError] = useState<string | null>(null)

  const {
    register,
    control,
    watch,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      club_name: '',
      city: '',
      plan: 'monthly',
      primary_color: DEFAULT_CLUB_COLORS.primary,
      secondary_color: DEFAULT_CLUB_COLORS.secondary,
      name: '',
      email: '',
      password: '',
    },
  })

  const plan = watch('plan')
  const facts = PLAN_FACTS[plan]

  const onSubmit = handleSubmit(async (values) => {
    setFormError(null)
    try {
      await signup({
        club_name: values.club_name,
        city: values.city?.trim() ? values.city.trim() : undefined,
        plan: values.plan,
        primary_color: values.primary_color,
        secondary_color: values.secondary_color,
        name: values.name,
        email: values.email,
        password: values.password,
      })
      // New clubs start as `pending`, so they always land on the status screen.
      navigate('/account-status', { replace: true })
    } catch (err) {
      setFormError(toMessage(err))
    }
  })

  return (
    <AuthLayout
      title={t('auth.signupTitle')}
      subtitle={t('auth.signupSubtitle')}
      wide
      footer={
        <>
          {t('auth.haveAccount')}{' '}
          <Link to="/login" className="font-medium text-primary hover:underline">
            {t('auth.login')}
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} className="space-y-5" noValidate>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field
            label={t('auth.clubName')}
            htmlFor="club_name"
            error={errors.club_name && t('auth.clubNameRequired')}
          >
            <Input id="club_name" autoFocus aria-invalid={Boolean(errors.club_name)} {...register('club_name')} />
          </Field>
          <Field label={t('auth.city')} htmlFor="city" hint={t('common.optional')}>
            <Input id="city" {...register('city')} />
          </Field>
        </div>

        <Field label={t('auth.plan')} hint={t('club.quotaLine', { count: facts.quota, price: money(facts.unit) })}>
          <Controller
            control={control}
            name="plan"
            render={({ field }) => (
              <SimpleSelect
                value={field.value}
                onValueChange={(v) => field.onChange(v as BillingPlan)}
                ariaLabel={t('auth.plan')}
                options={[
                  { value: 'monthly', label: t('plans.monthly') },
                  { value: 'yearly', label: t('plans.yearly') },
                ]}
              />
            )}
          />
        </Field>

        <div className="space-y-2">
          <Label>{t('auth.colors')}</Label>
          <Controller
            control={control}
            name="primary_color"
            render={({ field: primaryField }) => (
              <Controller
                control={control}
                name="secondary_color"
                render={({ field: secondaryField }) => (
                  <ColorPicker
                    primary={primaryField.value}
                    secondary={secondaryField.value}
                    onChange={({ primary, secondary }) => {
                      primaryField.onChange(primary)
                      secondaryField.onChange(secondary)
                    }}
                  />
                )}
              />
            )}
          />
        </div>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field label={t('auth.yourName')} htmlFor="name" error={errors.name && t('auth.nameRequired')}>
            <Input id="name" aria-invalid={Boolean(errors.name)} {...register('name')} />
          </Field>
          <Field label={t('auth.email')} htmlFor="email" error={errors.email && t('auth.emailInvalid')}>
            <Input
              id="email"
              type="email"
              autoComplete="email"
              aria-invalid={Boolean(errors.email)}
              {...register('email')}
            />
          </Field>
        </div>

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
