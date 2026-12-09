/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { VideoBillingInfo } from '@/features/video-generation/components/video-billing-info'
import { VIDEO_TASKS_QUERY_KEY } from '@/features/video-generation/constants'
import { api } from '@/lib/api'

import type { TaskLog } from '../../types'

export function VideoBillingCell({
  task,
  isAdmin,
}: {
  task: TaskLog
  isAdmin: boolean
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [upstreamId, setUpstreamId] = useState('')
  const mutation = useMutation({
    mutationFn: async (recover: boolean) => {
      const response = await api.post(
        `/api/task/${task.id}/${recover ? 'recover-submission' : 'billing/retry'}`,
        recover
          ? { upstream_task_id: upstreamId.trim() }
          : { confirm_frozen_price: task.billing?.status === 'review_pending' }
      )
      if (!response.data.success) throw new Error(response.data.message)
    },
    onSuccess: () => {
      toast.success(t('Task updated'))
      void queryClient.invalidateQueries({ queryKey: ['logs'] })
      void queryClient.invalidateQueries({ queryKey: VIDEO_TASKS_QUERY_KEY })
    },
    onError: (error) => toast.error(error.message),
  })
  if (!task.billing) return <span>-</span>
  const pending = task.billing.status === 'submit_pending'
  const retryable =
    task.billing.status === 'refund_pending' ||
    (task.status === 'SUCCESS' &&
      ['reserved', 'review_pending'].includes(task.billing.status))
  return (
    <div className='space-y-2'>
      <VideoBillingInfo billing={task.billing} />
      {isAdmin && retryable && (
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={mutation.isPending}
          onClick={() => mutation.mutate(false)}
        >
          {task.billing.status === 'review_pending'
            ? t('Confirm frozen price and settle')
            : t('Retry billing')}
        </Button>
      )}
      {isAdmin && pending && (
        <details className='max-w-64 text-xs'>
          <summary className='cursor-pointer'>
            {t('Recover submission')}
          </summary>
          <p className='my-2'>
            {t(
              'Enter the confirmed upstream task ID to resume polling without creating another task.'
            )}
          </p>
          <Input
            aria-label={t('Upstream task ID')}
            value={upstreamId}
            onChange={(event) => setUpstreamId(event.target.value)}
            maxLength={256}
          />
          <Button
            type='button'
            variant='outline'
            size='sm'
            className='mt-2'
            disabled={mutation.isPending || !upstreamId.trim()}
            onClick={() => mutation.mutate(true)}
          >
            {t('Recover submission')}
          </Button>
        </details>
      )}
    </div>
  )
}
