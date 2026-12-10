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
import { AddCircleIcon, MinusSignCircleIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from '@/components/ui/field'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from '@/components/ui/input-group'
import { NativeSelect } from '@/components/ui/native-select'

import type { VideoDefinition } from './video-model-config'

type ResolutionPriceRow = { id: number; resolution: string; price: string }

type Props = {
  value: VideoDefinition
  onChange: (value: VideoDefinition) => void
}

function normalizeVideoResolution(value: string): string {
  const resolution = value.trim().toLowerCase()
  return /^\d+$/.test(resolution) ? `${resolution}p` : resolution
}

export function VideoResolutionPrices(props: Props) {
  const { t } = useTranslation()
  const id = useId()
  // Keep incomplete numeric input and stable row keys until the next external
  // definition (for example, a template) replaces this editing draft.
  const [draft, setDraft] = useState<{
    source: VideoDefinition
    rows: ResolutionPriceRow[]
    defaultRowId?: number
  }>()
  const rows =
    draft?.source === props.value
      ? draft.rows
      : props.value.capabilities.resolutions.map((resolution, index) => ({
          id: index,
          resolution: resolution.replace(/^(\d+)p$/, '$1'),
          price: String(props.value.second_prices?.[resolution] ?? ''),
        }))
  const resolutions = rows.map((row) =>
    normalizeVideoResolution(row.resolution)
  )
  const defaultRowId =
    draft?.source === props.value
      ? draft.defaultRowId
      : rows[resolutions.indexOf(props.value.capabilities.defaults.resolution)]
          ?.id
  const invalidResolutions = resolutions.some(
    (resolution, index) =>
      !resolution || resolutions.indexOf(resolution) !== index
  )

  const changeRows = (nextRows: ResolutionPriceRow[]): void => {
    const nextResolutions = nextRows.map((row) =>
      normalizeVideoResolution(row.resolution)
    )
    const secondPrices = { ...props.value.second_prices }
    for (const resolution of props.value.capabilities.resolutions) {
      delete secondPrices[resolution]
    }
    for (const [index, row] of nextRows.entries()) {
      if (row.price !== '') {
        secondPrices[nextResolutions[index]] = Number(row.price)
      }
    }
    const nextDefaultIndex = nextRows.findIndex(
      (row) => row.id === defaultRowId
    )
    const defaultResolution =
      nextResolutions[nextDefaultIndex] || nextResolutions.find(Boolean) || ''
    const next: VideoDefinition = {
      ...props.value,
      second_prices: secondPrices,
      capabilities: {
        ...props.value.capabilities,
        resolutions: nextResolutions,
        defaults: {
          ...props.value.capabilities.defaults,
          resolution: defaultResolution,
        },
      },
    }
    setDraft({
      source: next,
      rows: nextRows,
      defaultRowId:
        nextRows[nextDefaultIndex]?.id ??
        nextRows[nextResolutions.indexOf(defaultResolution)]?.id,
    })
    props.onChange(next)
  }

  return (
    <FieldSet>
      <FieldLegend variant='label'>{t('Resolution pricing')}</FieldLegend>
      <FieldGroup className='gap-3'>
        <div className='text-muted-foreground grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] items-center gap-3 text-xs'>
          <span>{t('Resolution')}</span>
          <span>{t('USD per second')}</span>
          <Button
            type='button'
            variant='ghost'
            size='icon-sm'
            aria-label={t('Add resolution')}
            disabled={resolutions.includes('')}
            onClick={() =>
              changeRows([
                ...rows,
                {
                  id: Math.max(-1, ...rows.map((row) => row.id)) + 1,
                  resolution: '',
                  price: '',
                },
              ])
            }
          >
            <HugeiconsIcon icon={AddCircleIcon} strokeWidth={2} />
          </Button>
        </div>
        {rows.map((row, index) => {
          const invalid =
            !resolutions[index] ||
            resolutions.indexOf(resolutions[index]) !== index
          return (
            <div
              key={row.id}
              className='grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] items-start gap-3'
            >
              <Field data-invalid={invalid || undefined}>
                <FieldLabel
                  className='sr-only'
                  htmlFor={`${id}-resolution-${row.id}`}
                >
                  {t('Resolution')} {index + 1}
                </FieldLabel>
                <InputGroup>
                  <InputGroupInput
                    id={`${id}-resolution-${row.id}`}
                    inputMode='numeric'
                    placeholder='720'
                    value={row.resolution}
                    aria-invalid={invalid}
                    onChange={(event) =>
                      changeRows(
                        rows.map((entry) =>
                          entry.id === row.id
                            ? {
                                ...entry,
                                resolution: event.target.value.replace(
                                  /^(\d+)p$/i,
                                  '$1'
                                ),
                              }
                            : entry
                        )
                      )
                    }
                  />
                  {(!row.resolution || /^\d+$/.test(row.resolution)) && (
                    <InputGroupAddon align='inline-end'>p</InputGroupAddon>
                  )}
                </InputGroup>
              </Field>
              <Field>
                <FieldLabel
                  className='sr-only'
                  htmlFor={`${id}-price-${row.id}`}
                >
                  {t('USD per second')} {index + 1}
                </FieldLabel>
                <InputGroup>
                  <InputGroupInput
                    id={`${id}-price-${row.id}`}
                    type='number'
                    min='0'
                    step='any'
                    placeholder='0.00'
                    value={row.price}
                    onChange={(event) =>
                      changeRows(
                        rows.map((entry) =>
                          entry.id === row.id
                            ? { ...entry, price: event.target.value }
                            : entry
                        )
                      )
                    }
                  />
                  <InputGroupAddon align='inline-end'>$/s</InputGroupAddon>
                </InputGroup>
              </Field>
              <Button
                type='button'
                variant='ghost'
                size='icon-sm'
                aria-label={`${t('Remove resolution')} ${index + 1}`}
                onClick={() =>
                  changeRows(rows.filter((entry) => entry.id !== row.id))
                }
              >
                <HugeiconsIcon icon={MinusSignCircleIcon} strokeWidth={2} />
              </Button>
            </div>
          )
        })}
      </FieldGroup>
      {invalidResolutions && (
        <FieldDescription role='alert' className='text-destructive'>
          {t('Enter a unique resolution for each price.')}
        </FieldDescription>
      )}
      <Field>
        <FieldLabel htmlFor={`${id}-default-resolution`}>
          {t('Default resolution')}
        </FieldLabel>
        <NativeSelect
          id={`${id}-default-resolution`}
          value={props.value.capabilities.defaults.resolution}
          disabled={!resolutions.some(Boolean)}
          onChange={(event) => {
            const next: VideoDefinition = {
              ...props.value,
              capabilities: {
                ...props.value.capabilities,
                defaults: {
                  ...props.value.capabilities.defaults,
                  resolution: event.target.value,
                },
              },
            }
            setDraft({
              source: next,
              rows,
              defaultRowId: rows[resolutions.indexOf(event.target.value)]?.id,
            })
            props.onChange(next)
          }}
        >
          {[...new Set(resolutions.filter(Boolean))].map((resolution) => (
            <option key={resolution} value={resolution}>
              {resolution}
            </option>
          ))}
        </NativeSelect>
      </Field>
    </FieldSet>
  )
}
