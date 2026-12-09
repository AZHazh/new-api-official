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

import {
  getDisplayGroupRatio,
  getConfiguredGroupRatio,
} from '../lib/model-helpers'
import type { PricingModel } from '../types'

function formatSecondPrice(
  model: PricingModel,
  selectedGroup?: string,
  showRechargePrice = false,
  priceRate = 1,
  exchangeRate = 1
): string {
  const prices = Object.values(model.second_prices ?? {})
  if (!prices.length) return '-'
  let value = Math.min(...prices) * getDisplayGroupRatio(model, selectedGroup)
  if (showRechargePrice) value = (value * priceRate) / exchangeRate
  return formatCurrencyFromUSD(value, {
    digitsLarge: 4,
    digitsSmall: 6,
    abbreviate: false,
  })
}

export function SecondPriceSummary(props: {
  model: PricingModel
  selectedGroup?: string
  showRechargePrice?: boolean
  priceRate?: number
  exchangeRate?: number
}) {
  const { t } = useTranslation()
  return (
    <span className='font-mono text-sm'>
      {formatSecondPrice(
        props.model,
        props.selectedGroup,
        props.showRechargePrice,
        props.priceRate,
        props.exchangeRate
      )}{' '}
      / {t('second')} · {t('From')}
    </span>
  )
}

export function SecondPriceTable(props: {
  model: PricingModel
  groups?: string[]
  groupRatio?: Record<string, number>
  showRechargePrice?: boolean
  priceRate?: number
  exchangeRate?: number
}) {
  const { t } = useTranslation()
  const groups = props.groups ?? ['']
  const capabilities = props.model.video_capabilities
  return (
    <div className='space-y-3'>
      <p className='text-muted-foreground text-sm'>
        {t(
          'Video prices use requested output seconds. Frame alignment adds no charge.'
        )}
      </p>
      {capabilities && (
        <p className='text-sm'>
          {t('Video seconds')}:{' '}
          {capabilities.durations.values?.join(', ') ||
            `${capabilities.durations.min}–${capabilities.durations.max}`}{' '}
          · {t('Default video seconds')}: {capabilities.defaults.duration}
        </p>
      )}
      <div className='overflow-x-auto'>
        <table className='w-full text-sm'>
          <thead>
            <tr>
              <th className='p-2 text-left'>{t('Group')}</th>
              <th className='p-2 text-left'>{t('Resolution')}</th>
              <th className='p-2 text-right'>{t('Per-second')}</th>
            </tr>
          </thead>
          <tbody>
            {groups.flatMap((group) =>
              Object.entries(props.model.second_prices ?? {}).map(
                ([resolution, price]) => {
                  let amount =
                    price *
                    (group
                      ? getConfiguredGroupRatio(
                          props.groupRatio ?? props.model.group_ratio ?? {},
                          group
                        )
                      : 1)
                  if (props.showRechargePrice) {
                    amount =
                      (amount * (props.priceRate ?? 1)) /
                      (props.exchangeRate ?? 1)
                  }
                  return (
                    <tr key={`${group}:${resolution}`} className='border-t'>
                      <td className='p-2'>{group || t('Base Price')}</td>
                      <td className='p-2'>{resolution}</td>
                      <td className='p-2 text-right font-mono'>
                        {formatCurrencyFromUSD(amount, {
                          digitsLarge: 4,
                          digitsSmall: 6,
                          abbreviate: false,
                        })}
                      </td>
                    </tr>
                  )
                }
              )
            )}
          </tbody>
        </table>
      </div>
    </div>
  )
}
