import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Loader2 } from 'lucide-react'

import { api } from '@/lib/api'
import { useAuth } from '@/auth/AuthContext'
import { money } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Field, Label } from '@/components/ui/label'
import { SimpleSelect } from '@/components/ui/select'
import { Table, TBody, TD, TH, THead, TR } from '@/components/ui/table'
import { useToast } from '@/components/ui/toast'
import { ErrorState, PageHeader, useErrorMessage } from '@/components/feedback'
import { ColorPicker, ColorPreview } from '@/components/ColorPicker'
import { AccountStatusBadge, PlanBadge, RoleBadge } from '@/components/badges'
import { InfoHint } from '@/components/InfoHint'
import type { BillingPlan } from '@/types/api'

const HEX = /^#[0-9a-fA-F]{6}$/

/** Plan facts mirror `internal/billing`; the API stays the authority on price. */
const PLAN_FACTS: Record<BillingPlan, { quota: number; unit: number }> = {
  monthly: { quota: 15, unit: 500 },
  yearly: { quota: 100, unit: 400 },
}

export default function ClubSettingsPage() {
  const { t } = useTranslation()
  const { user, refreshUser } = useAuth()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()

  const clubQuery = useQuery({ queryKey: ['club'], queryFn: () => api.club.get() })
  const usersQuery = useQuery({ queryKey: ['club', 'users'], queryFn: () => api.club.users() })

  const [draft, setDraft] = useState<{
    name: string
    city: string
    logo_url: string
    primary: string
    secondary: string
    plan: BillingPlan
  } | null>(null)

  const club = clubQuery.data
  // Initialise the form the first time the club arrives, then let the user own it.
  if (club && draft === null) {
    setDraft({
      name: club.name,
      city: club.city ?? '',
      logo_url: club.logo_url ?? '',
      primary: club.primary_color,
      secondary: club.secondary_color,
      plan: club.plan,
    })
  }

  const save = useMutation({
    mutationFn: () => {
      if (!draft) throw new Error('no draft')
      return api.club.update({
        name: draft.name.trim(),
        city: draft.city.trim() ? draft.city.trim() : null,
        logo_url: draft.logo_url.trim() ? draft.logo_url.trim() : null,
        primary_color: draft.primary,
        secondary_color: draft.secondary,
        plan: draft.plan !== club?.plan ? draft.plan : undefined,
      })
    },
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: ['club'] })
      void queryClient.invalidateQueries({ queryKey: ['credits'] })
      void refreshUser()
      toast({
        title: updated.plan !== club?.plan ? t('club.planChanged') : t('club.updated'),
        variant: 'success',
      })
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  if (clubQuery.isError) {
    return <ErrorState error={clubQuery.error} onRetry={() => void clubQuery.refetch()} />
  }
  if (!club || !draft) {
    return <PageHeader title={t('club.title')} description={t('club.subtitle')} />
  }

  const facts = PLAN_FACTS[draft.plan]
  const canEditPlan = user?.role === 'owner'
  const colorsValid = HEX.test(draft.primary) && HEX.test(draft.secondary)

  return (
    <>
      <PageHeader
        title={t('club.title')}
        description={t('club.subtitle')}
        actions={
          <>
            <AccountStatusBadge status={club.status} />
            <PlanBadge plan={club.plan} />
          </>
        }
      />

      <Card>
        <CardHeader>
          <CardTitle>{t('club.name')}</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
            <Field label={t('club.name')} htmlFor="club_name">
              <Input
                id="club_name"
                value={draft.name}
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
              />
            </Field>
            <Field label={t('club.city')} htmlFor="club_city" hint={t('common.optional')}>
              <Input
                id="club_city"
                value={draft.city}
                onChange={(e) => setDraft({ ...draft, city: e.target.value })}
              />
            </Field>
            <Field label={t('club.logo')} htmlFor="club_logo" hint={t('common.optional')}>
              <Input
                id="club_logo"
                placeholder="https://…"
                value={draft.logo_url}
                onChange={(e) => setDraft({ ...draft, logo_url: e.target.value })}
              />
            </Field>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t('club.colors')}</CardTitle>
          <CardDescription>{t('club.colorsHint')}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <ColorPicker
            primary={draft.primary}
            secondary={draft.secondary}
            onChange={({ primary, secondary }) => setDraft({ ...draft, primary, secondary })}
          />
          <div className="space-y-2">
            <Label>{t('club.preview')}</Label>
            <ColorPreview primary={draft.primary} secondary={draft.secondary} name={draft.name} />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-1.5">
            {t('club.plan')}
            <InfoHint text={t('metricHints.codeQuota')} />
          </CardTitle>
          <CardDescription>{t('club.planHint')}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field
              label={t('club.plan')}
              hint={t('club.quotaLine', { count: facts.quota, price: money(facts.unit) })}
            >
              <SimpleSelect
                value={draft.plan}
                onValueChange={(v) => setDraft({ ...draft, plan: v as BillingPlan })}
                ariaLabel={t('club.plan')}
                className={canEditPlan ? undefined : 'pointer-events-none opacity-60'}
                options={[
                  { value: 'monthly', label: t('plans.monthly') },
                  { value: 'yearly', label: t('plans.yearly') },
                ]}
              />
            </Field>
          </div>
        </CardContent>
      </Card>

      <div className="flex items-center gap-3">
        <Button onClick={() => save.mutate()} disabled={save.isPending || !colorsValid || !draft.name.trim()}>
          {save.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
          {t('common.save')}
        </Button>
        {!colorsValid && <span className="text-sm text-destructive">#RRGGBB</span>}
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{t('club.team')}</CardTitle>
        </CardHeader>
        <CardContent className="p-0 pb-2">
          <Table>
            <THead>
              <TR>
                <TH>{t('common.name')}</TH>
                <TH>{t('auth.email')}</TH>
                <TH>{t('roles.owner')}</TH>
                <TH>{t('common.status')}</TH>
              </TR>
            </THead>
            <TBody>
              {(usersQuery.data?.items ?? []).map((u) => (
                <TR key={u.id}>
                  <TD className="font-medium">{u.name}</TD>
                  <TD className="text-muted-foreground">{u.email}</TD>
                  <TD>
                    <RoleBadge role={u.role} />
                  </TD>
                  <TD>
                    <AccountStatusBadge status={u.status} />
                  </TD>
                </TR>
              ))}
            </TBody>
          </Table>
        </CardContent>
      </Card>
    </>
  )
}
