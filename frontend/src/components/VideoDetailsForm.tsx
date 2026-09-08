import { Controller, useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Loader2 } from 'lucide-react'

import { api } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input, Textarea } from '@/components/ui/input'
import { Field, Label } from '@/components/ui/label'
import { SimpleSelect } from '@/components/ui/select'
import { cn } from '@/lib/utils'
import { CANONICAL_TAGS, SKILL_LEVELS, tagLabel } from '@/lib/tokens'
import type { CreateVideoPayload, SkillLevel } from '@/types/api'

// `points` is coerced because number inputs hand back strings. The backend only
// requires non-negative; 120–430 is the seeded convention shown as a hint.
export const videoSchema = z.object({
  title_ru: z.string().trim().min(1),
  title_en: z.string().trim().optional(),
  description_ru: z.string().trim().optional(),
  description_en: z.string().trim().optional(),
  skill_level: z.enum(['novice', 'beginner', 'intermediate', 'advanced', 'expert']),
  tags: z.array(z.string()),
  points: z.coerce.number().int().min(0).max(100000),
  trainer_id: z.string(),
})

export type VideoFormValues = z.infer<typeof videoSchema>

export const emptyVideoForm: VideoFormValues = {
  title_ru: '',
  title_en: '',
  description_ru: '',
  description_en: '',
  skill_level: 'novice',
  tags: [],
  points: 200,
  trainer_id: '',
}

/** Trims optional strings to null so the API stores absence, not empty text. */
export function toPayload(values: VideoFormValues): CreateVideoPayload {
  const orNull = (s?: string) => (s && s.trim() ? s.trim() : null)
  return {
    title_ru: values.title_ru.trim(),
    title_en: orNull(values.title_en),
    description_ru: orNull(values.description_ru),
    description_en: orNull(values.description_en),
    skill_level: values.skill_level,
    tags: values.tags,
    points: values.points,
    // An empty selection clears the attribution; the API reads '' as "no trainer".
    trainer_id: values.trainer_id ? values.trainer_id : '',
  }
}

export function VideoDetailsForm({
  defaultValues,
  onSubmit,
  submitLabel,
  extraActions,
  /** The DARF library has no trainers to credit. */
  showTrainer = true,
}: {
  defaultValues: VideoFormValues
  onSubmit: (values: VideoFormValues) => Promise<void>
  submitLabel: string
  extraActions?: React.ReactNode
  showTrainer?: boolean
}) {
  const { t, i18n } = useTranslation()
  const trainers = useQuery({
    queryKey: ['trainers'],
    queryFn: () => api.trainers.list(),
    enabled: showTrainer,
  })

  const {
    register,
    control,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<VideoFormValues>({ resolver: zodResolver(videoSchema), defaultValues })

  return (
    <form onSubmit={handleSubmit(onSubmit)} className="space-y-5" noValidate>
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <Field
          label={t('upload.titleRu')}
          htmlFor="title_ru"
          error={errors.title_ru && t('upload.titleRequired')}
        >
          <Input id="title_ru" aria-invalid={Boolean(errors.title_ru)} {...register('title_ru')} />
        </Field>
        <Field label={t('upload.titleEn')} htmlFor="title_en" hint={t('common.optional')}>
          <Input id="title_en" {...register('title_en')} />
        </Field>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <Field label={t('upload.descRu')} htmlFor="description_ru" hint={t('common.optional')}>
          <Textarea id="description_ru" rows={4} {...register('description_ru')} />
        </Field>
        <Field label={t('upload.descEn')} htmlFor="description_en" hint={t('common.optional')}>
          <Textarea id="description_en" rows={4} {...register('description_en')} />
        </Field>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <Field label={t('upload.level')}>
          <Controller
            control={control}
            name="skill_level"
            render={({ field }) => (
              <SimpleSelect
                value={field.value}
                onValueChange={(v) => field.onChange(v as SkillLevel)}
                ariaLabel={t('upload.level')}
                options={SKILL_LEVELS.map((l) => ({ value: l, label: t(`levels.${l}`) }))}
              />
            )}
          />
        </Field>

        {showTrainer && (
          <Field label={t('upload.trainer')} hint={t('upload.trainerHint')}>
            <Controller
              control={control}
              name="trainer_id"
              render={({ field }) => (
                <SimpleSelect
                  value={field.value}
                  onValueChange={field.onChange}
                  ariaLabel={t('upload.trainer')}
                  options={[
                    { value: '', label: t('videos.noTrainer') },
                    ...(trainers.data?.items ?? []).map((tr) => ({ value: tr.id, label: tr.name })),
                  ]}
                />
              )}
            />
          </Field>
        )}

        <Field label={t('upload.points')} htmlFor="points" hint={t('upload.pointsHint')}>
          <Input id="points" type="number" min={0} step={10} {...register('points')} />
        </Field>
      </div>

      <Controller
        control={control}
        name="tags"
        render={({ field }) => (
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label>{t('upload.tags')}</Label>
              <span className="text-xs text-muted-foreground">
                {t('upload.tagsLimit', { count: field.value.length })}
              </span>
            </div>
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

      <div className="flex flex-wrap items-center gap-2">
        <Button type="submit" disabled={isSubmitting}>
          {isSubmitting && <Loader2 className="h-4 w-4 animate-spin" />}
          {submitLabel}
        </Button>
        {extraActions}
      </div>
    </form>
  )
}
