import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useMutation } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Loader2 } from 'lucide-react'

import { api } from '@/lib/api'
import { useAuth } from '@/auth/AuthContext'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/label'
import { Avatar } from '@/components/ui/table'
import { useToast } from '@/components/ui/toast'
import { PageHeader, useErrorMessage } from '@/components/feedback'
import { AccountStatusBadge, PlanBadge, RoleBadge } from '@/components/badges'

const profileSchema = z.object({ name: z.string().trim().min(1) })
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
  const { t } = useTranslation()
  const { user, club, accent } = useAuth()
  const { toast } = useToast()
  const toMessage = useErrorMessage()

  if (!user) return null

  return (
    <>
      <PageHeader title={t('profile.title')} description={t('profile.subtitle')} />

      <Card>
        <CardContent className="flex flex-wrap items-center gap-4 p-5">
          <Avatar name={user.name} color={accent} size={56} />
          <div className="min-w-0 flex-1 space-y-1.5">
            <p className="text-lg font-semibold">{user.name}</p>
            <p className="text-sm text-muted-foreground">{user.email}</p>
            <div className="flex flex-wrap items-center gap-1.5">
              <RoleBadge role={user.role} />
              <AccountStatusBadge status={user.status} />
              {club && <PlanBadge plan={club.plan} />}
              {club && <span className="text-sm text-muted-foreground">{club.name}</span>}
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
  const { t } = useTranslation()
  const { user, refreshUser } = useAuth()

  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<ProfileValues>({
    resolver: zodResolver(profileSchema),
    defaultValues: { name: user?.name ?? '' },
  })

  const save = useMutation({
    mutationFn: (values: ProfileValues) => api.profile.update({ name: values.name.trim() }),
    onSuccess: () => {
      void refreshUser()
      onSaved()
    },
    onError,
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('common.name')}</CardTitle>
        <CardDescription>{t('profile.subtitle')}</CardDescription>
      </CardHeader>
      <CardContent>
        <form
          onSubmit={handleSubmit(async (values) => {
            await save.mutateAsync(values)
          })}
          className="flex flex-wrap items-end gap-3"
          noValidate
        >
          <Field
            label={t('auth.yourName')}
            htmlFor="name"
            error={errors.name && t('auth.nameRequired')}
            className="min-w-[240px] flex-1"
          >
            <Input id="name" aria-invalid={Boolean(errors.name)} {...register('name')} />
          </Field>
          <Button type="submit" disabled={isSubmitting}>
            {isSubmitting && <Loader2 className="h-4 w-4 animate-spin" />}
            {t('common.save')}
          </Button>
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
