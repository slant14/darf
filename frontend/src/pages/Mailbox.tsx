import { useState } from 'react'
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router-dom'
import { Mail, MailOpen, Send } from 'lucide-react'

import { api } from '@/lib/api'
import { formatDate } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input, Textarea } from '@/components/ui/input'
import { Field } from '@/components/ui/label'
import { Skeleton, Switch } from '@/components/ui/misc'
import { Label } from '@/components/ui/label'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useToast } from '@/components/ui/toast'
import { EmptyState, ErrorState, PageHeader, useErrorMessage } from '@/components/feedback'
import { Badge } from '@/components/ui/badge'

export default function MailboxPage() {
  const { t, i18n } = useTranslation()
  const { toast } = useToast()
  const toMessage = useErrorMessage()
  const queryClient = useQueryClient()
  const [unreadOnly, setUnreadOnly] = useState(false)
  const [replyOpen, setReplyOpen] = useState(false)
  const [subject, setSubject] = useState('')
  const [body, setBody] = useState('')
  const [requestID, setRequestID] = useState<string | null>(null)

  const query = useInfiniteQuery({
    queryKey: ['messages', { unreadOnly }],
    queryFn: ({ pageParam }) => api.messages.list({ unread: unreadOnly, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

  const markRead = useMutation({
    mutationFn: (id: string) => api.messages.markRead(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['messages'] })
    },
  })

  const reply = useMutation({
    mutationFn: () => api.messages.reply({ request_id: requestID, subject, body }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['messages'] })
      toast({ title: t('mailbox.replySent'), variant: 'success' })
      setReplyOpen(false)
      setSubject('')
      setBody('')
      setRequestID(null)
    },
    onError: (err) => toast({ title: toMessage(err), variant: 'error' }),
  })

  const messages = query.data?.pages.flatMap((p) => p.items) ?? []

  return (
    <>
      <PageHeader
        title={t('mailbox.title')}
        description={t('mailbox.subtitle')}
        actions={
          <>
            <div className="flex items-center gap-2 rounded-chip border border-border px-3 py-2">
              <Switch id="unread_only" checked={unreadOnly} onCheckedChange={setUnreadOnly} />
              <Label htmlFor="unread_only" className="text-xs">
                {t('mailbox.unread')}
              </Label>
            </div>
            <Button onClick={() => setReplyOpen(true)}>
              <Send className="h-4 w-4" />
              {t('mailbox.reply')}
            </Button>
          </>
        }
      />

      {query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.isPending ? (
        <div className="space-y-3">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-24 w-full" />
          ))}
        </div>
      ) : messages.length === 0 ? (
        <Card>
          <EmptyState icon={<Mail className="h-5 w-5" />} title={t('mailbox.empty')} />
        </Card>
      ) : (
        <div className="space-y-3">
          {messages.map((m) => {
            const unread = m.sender === 'platform' && !m.read_at
            return (
              <Card key={m.id} className={cn(unread && 'border-primary/40')}>
                <CardContent className="space-y-3 p-5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      {unread ? (
                        <Mail className="h-4 w-4 text-primary" />
                      ) : (
                        <MailOpen className="h-4 w-4 text-muted-foreground" />
                      )}
                      <p className="font-medium">{m.subject}</p>
                      <Badge variant={m.sender === 'platform' ? 'brand' : 'muted'}>
                        {m.sender === 'platform' ? t('mailbox.fromPlatform') : t('mailbox.fromClub')}
                      </Badge>
                    </div>
                    <span className="text-xs text-muted-foreground">
                      {formatDate(m.created_at, i18n.language)}
                      {m.author_name ? ` · ${m.author_name}` : ''}
                    </span>
                  </div>

                  <p className="whitespace-pre-line text-sm text-muted-foreground">{m.body}</p>

                  <div className="flex flex-wrap items-center gap-2">
                    {m.request_id && (
                      <Button variant="outline" size="sm" asChild>
                        <Link to={`/training-requests/${m.request_id}`}>{t('mailbox.openRequest')}</Link>
                      </Button>
                    )}
                    {m.request_id && (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => {
                          setRequestID(m.request_id)
                          setSubject(`Re: ${m.subject}`)
                          setReplyOpen(true)
                        }}
                      >
                        <Send className="h-4 w-4" />
                        {t('mailbox.reply')}
                      </Button>
                    )}
                    {unread && (
                      <Button variant="ghost" size="sm" onClick={() => markRead.mutate(m.id)}>
                        <MailOpen className="h-4 w-4" />
                        {t('mailbox.markRead')}
                      </Button>
                    )}
                  </div>
                </CardContent>
              </Card>
            )
          })}

          {query.hasNextPage && (
            <div className="flex justify-center">
              <Button
                variant="outline"
                onClick={() => void query.fetchNextPage()}
                disabled={query.isFetchingNextPage}
              >
                {query.isFetchingNextPage ? t('common.loading') : t('common.loadMore')}
              </Button>
            </div>
          )}
        </div>
      )}

      <Dialog open={replyOpen} onOpenChange={setReplyOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('mailbox.reply')}</DialogTitle>
          </DialogHeader>
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault()
              if (subject.trim() && body.trim()) reply.mutate()
            }}
          >
            <Field label={t('mailbox.replySubject')} htmlFor="reply_subject">
              <Input
                id="reply_subject"
                value={subject}
                onChange={(e) => setSubject(e.target.value)}
                autoFocus
              />
            </Field>
            <Field label={t('mailbox.replyBody')} htmlFor="reply_body">
              <Textarea id="reply_body" rows={6} value={body} onChange={(e) => setBody(e.target.value)} />
            </Field>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setReplyOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" disabled={!subject.trim() || !body.trim() || reply.isPending}>
                {t('common.send')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  )
}
