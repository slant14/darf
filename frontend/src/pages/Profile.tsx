import { useState } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useMutation } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Loader2 } from 'lucide-react'

import { api } from '@/lib/api'
import { useAuth } from '@/auth/AuthContext'
import { bilingual } from '@/lib/format'
import { SPORTS } from '@/lib/tokens'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input, Textarea } from '@/components/ui/input'
import { Field } from '@/components/ui/label'
import { SimpleSelect } from '@/components/ui/select'
import { Avatar } from '@/components/ui/table'
import { useToast } from '@/components/ui/toast'
import { PageHeader, useErrorMessage } from '@/components/feedback'
import { AccountStatusBadge, RoleBadge, SportBadge, VerifiedBadge } from '@/components/badges'
import type { Sport } from '@/types/api'

const profileSchema = z.object({
  name_ru: z.string().trim().min(1),
  name_en: z.string().trim().optional(),
  bio_ru: z.string().trim().optional(),
  bio_en: z.string().trim().optional(),
  avatar_url: z.string().trim().optional(),
  accent_color: z
    .string()
    .trim()
    .regex(/^#[0-9a-fA-F]{6}$/),
  sport: z.enum(['soccer', 'boxing']),
})
type ProfileValues = z.infer<typeof profileSchema>

const passwordSchema = z
  .object({
    current_password: z.string().min(1),
    new_password: z.string().min(8),
    confirm_password: z.string().min(8),
  })
  .refine((v) => v.new_password === v.confirm_password, { path: ['confirm_password'] })
type PasswordValues = z.infer<typeof passwordSchema>

export default function ProfilePage() {
  const { t, i18n } = useTranslation()
  const { user } = useAuth()
  const { toast } = useToast()
  const toMessage = useErrorMessage()

  if (!user) return null

  return (
    <>
      <PageHeader title={t('profile.title')} description={t('profile.subtitle')} />

      <Card>
        <CardContent className="flex flex-wrap items-center gap-4 p-5">
          <Avatar
            src={user.avatar_url}
            name={bilingual(user.name, i18n.language)}
            color={user.accent_color}
            size={56}
          />
          <div className="min-w-0 flex-1 space-y-1.5">
            <p className="flex flex-wrap items-center gap-2 text-lg font-semibold">
              {bilingual(user.name, i18n.language)}
              <VerifiedBadge verified={user.verified} />
            </p>
            <p className="text-sm text-muted-foreground">{user.email}</p>
            <div className="flex flex-wrap items-center gap-1.5">
              <SportBadge sport={user.sport} />
              <RoleBadge role={user.role} />
              <AccountStatusBadge status={user.status} />
            </div>
          </div>
        </CardContent>
      </Card>

      <ProfileForm
        onSaved={() => toast({ title: t('profile.updated'), variant: 'success' })}
        onError={(err) => toast({ title: toMessage(err), variant: 'error' })}
      />

      <PasswordForm
        onSaved={() => toast({ title: t('auth.passwordChanged'), variant: 'success' })}
        onError={(err) => toast({ title: toMessage(err), variant: 'error' })}
      />
    </>
  )
}

function ProfileForm({ onSaved, onError }: { onSaved: () => void; onError: (err: unknown) => void }) {
  const { t, i18n } = useTranslation()
  const { user, refreshUser } = useAuth()

  const {
    register,
    control,
    watch,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<ProfileValues>({
    resolver: zodResolver(profileSchema),
    defaultValues: {
      name_ru: user?.name.ru ?? '',
      name_en: user?.name.en ?? '',
      bio_ru: user?.bio.ru ?? '',
      bio_en: user?.bio.en ?? '',
      avatar_url: user?.avatar_url ?? '',
      accent_color: user?.accent_color ?? '#22E06B',
      sport: user?.sport ?? 'soccer',
    },
  })

  const accent = watch('accent_color')
  const nameRu = watch('name_ru')

  const save = useMutation({
    mutationFn: (values: ProfileValues) => {
      const orNull = (s?: string) => (s && s.trim() ? s.trim() : null)
      return api.profile.update({
        name_ru: values.name_ru.trim(),
        name_en: orNull(values.name_en),
        bio_ru: orNull(values.bio_ru),
        bio_en: orNull(values.bio_en),
        avatar_url: orNull(values.avatar_url),
        accent_color: values.accent_color,
        sport: values.sport,
      })
    },
    onSuccess: () => {
      void refreshUser()
      onSaved()
    },
    onError,
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('profile.publicName')}</CardTitle>
        {/* The app renders a "Тренер" prefix over the bare stored name (spec §1). */}
        <CardDescription>
          {t('profile.coachPrefix', { name: `Тренер${nameRu || '…'}` })}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form
          onSubmit={handleSubmit(async (values) => {
            await save.mutateAsync(values)
          })}
          className="space-y-5"
          noValidate
        >
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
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

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field label={t('profile.bioRu')} htmlFor="bio_ru" hint={t('common.optional')}>
              <Textarea id="bio_ru" rows={4} {...register('bio_ru')} />
            </Field>
            <Field label={t('profile.bioEn')} htmlFor="bio_en" hint={t('common.optional')}>
              <Textarea id="bio_en" rows={4} {...register('bio_en')} />
            </Field>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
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

            <Field label={t('profile.avatarUrl')} htmlFor="avatar_url" hint={t('common.optional')}>
              <Input id="avatar_url" placeholder="https://…" {...register('avatar_url')} />
            </Field>

            <Field
              label={t('profile.accentColor')}
              htmlFor="accent_color"
              error={errors.accent_color && '#RRGGBB'}
            >
              <div className="flex items-center gap-2">
                <Input
                  id="accent_color"
                  aria-invalid={Boolean(errors.accent_color)}
                  {...register('accent_color')}
                />
                <span
                  aria-hidden
                  className="h-9 w-9 shrink-0 rounded-chip border border-border"
                  style={{ backgroundColor: /^#[0-9a-fA-F]{6}$/.test(accent) ? accent : 'transparent' }}
                />
              </div>
            </Field>
          </div>

          <div className="flex items-center gap-3">
            <Button type="submit" disabled={isSubmitting}>
              {isSubmitting && <Loader2 className="h-4 w-4 animate-spin" />}
              {t('common.save')}
            </Button>
            <Avatar
              src={watch('avatar_url') || null}
              name={bilingual({ ru: nameRu, en: watch('name_en') ?? null }, i18n.language)}
              color={accent}
              size={36}
            />
          </div>
        </form>
      </CardContent>
    </Card>
  )
}

function PasswordForm({ onSaved, onError }: { onSaved: () => void; onError: (err: unknown) => void }) {
  const { t } = useTranslation()
  const [done, setDone] = useState(false)

  const {
    register,
    handleSubmit,
    reset,
    formState: { errors, isSubmitting },
  } = useForm<PasswordValues>({
    resolver: zodResolver(passwordSchema),
    defaultValues: { current_password: '', new_password: '', confirm_password: '' },
  })

  const change = useMutation({
    mutationFn: (values: PasswordValues) =>
      api.profile.changePassword(values.current_password, values.new_password),
    onSuccess: () => {
      reset()
      setDone(true)
      onSaved()
    },
    onError,
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('profile.security')}</CardTitle>
        <CardDescription>{t('auth.changePassword')}</CardDescription>
      </CardHeader>
      <CardContent>
        <form
          onSubmit={handleSubmit(async (values) => {
            setDone(false)
            await change.mutateAsync(values)
          })}
          className="space-y-4"
          noValidate
        >
          <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
            <Field label={t('auth.currentPassword')} htmlFor="current_password">
              <Input
                id="current_password"
                type="password"
                autoComplete="current-password"
                aria-invalid={Boolean(errors.current_password)}
                {...register('current_password')}
              />
            </Field>
            <Field
              label={t('auth.newPassword')}
              htmlFor="new_password"
              hint={t('auth.passwordHint')}
              error={errors.new_password && t('auth.passwordHint')}
            >
              <Input
                id="new_password"
                type="password"
                autoComplete="new-password"
                aria-invalid={Boolean(errors.new_password)}
                {...register('new_password')}
              />
            </Field>
            <Field
              label={t('auth.confirmPassword')}
              htmlFor="confirm_password"
              error={errors.confirm_password && t('auth.passwordMismatch')}
            >
              <Input
                id="confirm_password"
                type="password"
                autoComplete="new-password"
                aria-invalid={Boolean(errors.confirm_password)}
                {...register('confirm_password')}
              />
            </Field>
          </div>

          <div className="flex items-center gap-3">
            <Button type="submit" variant="secondary" disabled={isSubmitting}>
              {isSubmitting && <Loader2 className="h-4 w-4 animate-spin" />}
              {t('auth.changePassword')}
            </Button>
            {done && <span className="text-sm text-primary">{t('auth.passwordChanged')}</span>}
          </div>
        </form>
      </CardContent>
    </Card>
  )
}
