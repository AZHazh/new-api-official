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
import { useTranslation } from 'react-i18next'

import { formatCurrencyFromUSD } from '@/lib/currency'

import type { VideoTask } from '../types'

const BILLING_LABELS: Record<string, string> = {
  reserved: 'Payment reserved',
  settled: 'Payment settled',
  refunded: 'Payment refunded',
  refund_pending: 'Refund pending',
  submit_pending: 'Submission confirmation pending',
  review_pending: 'Price review pending',
}

export function VideoBillingInfo({
  billing,
}: {
  billing: VideoTask['billing']
}) {
  const { t } = useTranslation()
  if (!billing) return null
  const amount = billing.amount ?? billing.reserved_amount
  return (
    <div className='text-muted-foreground space-y-1 text-xs'>
      <p>
        {t(BILLING_LABELS[billing.status] ?? 'Payment pending')} ·{' '}
        {formatCurrencyFromUSD(amount, {
          digitsLarge: 4,
          digitsSmall: 6,
          abbreviate: false,
        })}{' '}
        · {billing.seconds}
        {t('second')} · {billing.resolution}
      </p>
      {billing.reason && (
        <p className='max-w-72 break-words'>{billing.reason}</p>
      )}
    </div>
  )
}
