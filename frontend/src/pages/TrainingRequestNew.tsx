import { useState } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useMutation } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Loader2 } from 'lucide-react'

import { api } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input, Textarea } from '@/components/ui/input'
import { Field, Label } from '@/components/ui/label'
import { SimpleSelect } from '@/components/ui/select'
import { useToast } from '@/components/ui/toast'
import { PageHeader, useErrorMessage } from '@/components/feedback'
import { CANONICAL_TAGS, SKILL_LEVELS, tagLabel } from '@/lib/tokens'
import { cn } from '@/lib/utils'
import type { SkillLevel } from '@/types/api'

const schema = z.object({
  title: z.string().trim().min(1),
  description: z.string().trim().min(10),
  skill_level: z.enum(['novice', 'beginner', 'intermediate', 'advanced', 'expert']),
  tags: z.array(z.string()),
  equipment: z.string().trim().optional(),
  athletes: z.coerce.number().int().min(0).max(1000),
})

type FormValues = z.infer<typeof schema>

/**
 * Step one of a special-training request: describe the exercise. The reference
 * video is uploaded on the request page that follows, because the draft has to
 * exist before a file can be attached to it.
 */
export default function TrainingRequestNewPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const [formError, setFormError] = useState<string | null>(null)

  const {
    register,
    control,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      title: '',
      description: '',
      skill_level: 'intermediate',
      tags: [],
      equipment: '',
      athletes: 1,
    },
  })

  const create = useMutation({
    mutationFn: (values: FormValues) =>
      api.requests.create({
        title: values.title.trim(),
        description: values.description.trim(),
        skill_level: values.skill_level,
        tags: values.tags,
        equipment: values.equipment?.trim() ? values.equipment.trim() : null,
        athletes: values.athletes > 0 ? values.athletes : null,
      }),
    onSuccess: (req) => {
      toast({ title: t('common.saved'), variant: 'success' })
      navigate(`/training-requests/${req.id}`)
    },
    onError: (err) => setFormError(toMessage(err)),
  })

  return (
    <>
      <PageHeader title={t('requests.new')} description={t('requests.newSubtitle')} />

      <Card>
        <CardHeader>
          <CardTitle>{t('requests.formTitle')}</CardTitle>
          <CardDescription>{t('requests.videoHint')}</CardDescription>
        </CardHeader>
        <CardContent>
          <form
            className="space-y-5"
            noValidate
            onSubmit={handleSubmit(async (values) => {
              setFormError(null)
              await create.mutateAsync(values)
            })}
          >
            <Field
              label={t('requests.formTitle')}
              htmlFor="title"
              error={errors.title && t('upload.titleRequired')}
            >
              <Input
                id="title"
                autoFocus
                placeholder={t('requests.formTitlePlaceholder')}
                aria-invalid={Boolean(errors.title)}
                {...register('title')}
              />
            </Field>

            <Field
              label={t('requests.description')}
              htmlFor="description"
              error={errors.description && t('errors.validation')}
            >
              <Textarea
                id="description"
                rows={6}
                placeholder={t('requests.descriptionPlaceholder')}
                aria-invalid={Boolean(errors.description)}
                {...register('description')}
              />
            </Field>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
              <Field label={t('requests.level')}>
                <Controller
                  control={control}
                  name="skill_level"
                  render={({ field }) => (
                    <SimpleSelect
                      value={field.value}
                      onValueChange={(v) => field.onChange(v as SkillLevel)}
                      ariaLabel={t('requests.level')}
                      options={SKILL_LEVELS.map((l) => ({ value: l, label: t(`levels.${l}`) }))}
                    />
                  )}
                />
              </Field>
              <Field label={t('requests.equipment')} htmlFor="equipment" hint={t('common.optional')}>
                <Input
                  id="equipment"
                  placeholder={t('requests.equipmentPlaceholder')}
                  {...register('equipment')}
                />
              </Field>
              <Field label={t('requests.athletes')} htmlFor="athletes">
                <Input id="athletes" type="number" min={0} step={1} {...register('athletes')} />
              </Field>
            </div>

            <Controller
              control={control}
              name="tags"
              render={({ field }) => (
                <div className="space-y-2">
                  <Label>{t('requests.tags')}</Label>
                  <div className="flex flex-wrap gap-2">
                    {CANONICAL_TAGS.map((tag) => {
                      const active = field.value.includes(tag.ru)
                      return (
                        <button
                          key={tag.ru}
                          type="button"
                          aria-pressed={active}
                          onClick={() =>
                            field.onChange(
                              active
                                ? field.value.filter((v: string) => v !== tag.ru)
                                : [...field.value, tag.ru],
                            )
                          }
                          className={cn(
                            'rounded-chip border px-2.5 py-1 text-xs font-medium transition-colors focus-ring',
                            active
                              ? 'border-primary bg-primary/15 text-primary'
                              : 'border-border text-muted-foreground hover:border-foreground/30 hover:text-foreground',
                          )}
                        >
                          {tagLabel(tag.ru, i18n.language)}
                        </button>
                      )
                    })}
                  </div>
                </div>
              )}
            />

            {formError && (
              <p role="alert" className="rounded-chip bg-destructive/10 px-3 py-2 text-sm text-destructive">
                {formError}
              </p>
            )}

            <div className="flex flex-wrap items-center gap-2">
              <Button type="submit" disabled={isSubmitting}>
                {isSubmitting && <Loader2 className="h-4 w-4 animate-spin" />}
                {t('common.next')}
              </Button>
              <Button type="button" variant="ghost" onClick={() => navigate('/training-requests')}>
                {t('common.cancel')}
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>
    </>
  )
}
