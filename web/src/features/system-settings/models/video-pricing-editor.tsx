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
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { JsonCodeEditor } from '@/components/json-code-editor'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'

import {
  defaultVideoDefinition,
  getVideoConfig,
  normalizeVideoDefinition,
  type VideoDefinition,
} from './video-model-config'

type Props = {
  value?: VideoDefinition
  onChange: (value: VideoDefinition) => void
  onValidityChange?: (valid: boolean) => void
}

const MEDIA_FIELDS = [
  { type: 'image', field: 'images' },
  { type: 'video', field: 'metadata.video_urls' },
  { type: 'audio', field: 'metadata.audio_urls' },
] as const

export function VideoPricingEditor(props: Props) {
  const { t } = useTranslation()
  const templates = useQuery({
    queryKey: ['video-model-config'],
    queryFn: getVideoConfig,
    staleTime: 60_000,
  })
  const value = props.value ?? defaultVideoDefinition()
  const caps = value.capabilities
  const [jsonDraft, setJsonDraft] = useState<{
    source: string
    value: string
  }>()
  const serialized = JSON.stringify(caps, null, 2)
  const changeCapabilities = (
    next: Partial<VideoDefinition['capabilities']>
  ) => {
    setJsonDraft(undefined)
    props.onValidityChange?.(true)
    props.onChange({ ...value, capabilities: { ...caps, ...next } })
  }

  return (
    <div className='space-y-4'>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Video prices use requested output seconds. Frame alignment adds no charge.'
        )}
      </p>
      <Field>
        <FieldLabel htmlFor='video-template'>
          {t('Video capability template')}
        </FieldLabel>
        <NativeSelect
          id='video-template'
          value=''
          onChange={(event) => {
            const template =
              templates.data?.templates[event.target.value] ??
              templates.data?.data.models[event.target.value]
            if (template) {
              setJsonDraft(undefined)
              props.onValidityChange?.(true)
              const prices = Object.fromEntries(
                template.capabilities.resolutions.flatMap((r) =>
                  value.second_prices?.[r] ? [[r, value.second_prices[r]]] : []
                )
              )
              props.onChange({
                ...structuredClone(template),
                billing_mode: 'per_second',
                second_prices: prices,
              })
            }
          }}
        >
          <option value=''>{t('Select a template')}</option>
          {Object.keys({
            ...templates.data?.templates,
            ...templates.data?.data.models,
          })
            .sort()
            .map((name) => (
              <option key={name} value={name}>
                {name}
              </option>
            ))}
        </NativeSelect>
      </Field>
      <Field>
        <FieldLabel htmlFor='video-protocol'>{t('Video protocol')}</FieldLabel>
        <NativeSelect
          id='video-protocol'
          value={value.protocol}
          onChange={(event) =>
            props.onChange({
              ...value,
              protocol: event.target.value as VideoDefinition['protocol'],
            })
          }
        >
          <option value='inherit'>{t('Use channel video protocol')}</option>
          <option value='videos'>/v1/videos</option>
          <option value='legacy_video'>/v1/video/generations</option>
          <option value='minimax_native'>MiniMax /v1/video_generation</option>
        </NativeSelect>
      </Field>
      <Field>
        <FieldLabel htmlFor='video-resolutions'>
          {t('Video resolutions')}
        </FieldLabel>
        <Input
          id='video-resolutions'
          key={caps.resolutions.join(',')}
          defaultValue={caps.resolutions.join(', ')}
          placeholder='480p, 768p, 1088p'
          onBlur={(event) => {
            const resolutions = [
              ...new Set(
                event.target.value
                  .split(',')
                  .map((v) => v.trim().toLowerCase())
                  .filter(Boolean)
              ),
            ]
            setJsonDraft(undefined)
            props.onValidityChange?.(true)
            props.onChange({
              ...value,
              second_prices: Object.fromEntries(
                Object.entries(value.second_prices ?? {}).filter(([r]) =>
                  resolutions.includes(r)
                )
              ),
              capabilities: {
                ...caps,
                resolutions,
                defaults: {
                  ...caps.defaults,
                  resolution: resolutions.includes(caps.defaults.resolution)
                    ? caps.defaults.resolution
                    : (resolutions[0] ?? ''),
                },
              },
            })
          }}
        />
        <FieldDescription>
          {t(
            'Comma-separated upstream values; every resolution requires a price.'
          )}
        </FieldDescription>
      </Field>
      <Field>
        <FieldLabel htmlFor='video-default-resolution'>
          {t('Default resolution')}
        </FieldLabel>
        <NativeSelect
          id='video-default-resolution'
          value={caps.defaults.resolution}
          onChange={(event) =>
            changeCapabilities({
              defaults: { ...caps.defaults, resolution: event.target.value },
            })
          }
        >
          {caps.resolutions.map((r) => (
            <option key={r} value={r}>
              {r}
            </option>
          ))}
        </NativeSelect>
      </Field>
      <div className='grid gap-3 sm:grid-cols-2'>
        {caps.resolutions.map((resolution) => (
          <Field key={resolution}>
            <FieldLabel htmlFor={`second-price-${resolution}`}>
              {resolution} · {t('USD per second')}
            </FieldLabel>
            <Input
              id={`second-price-${resolution}`}
              type='number'
              min='0'
              step='any'
              value={value.second_prices?.[resolution] ?? ''}
              onChange={(event) =>
                props.onChange({
                  ...value,
                  second_prices: {
                    ...value.second_prices,
                    [resolution]: Number(event.target.value),
                  },
                })
              }
            />
          </Field>
        ))}
      </div>
      <Field>
        <FieldLabel htmlFor='video-duration-values'>
          {t('Allowed video seconds')}
        </FieldLabel>
        <Input
          id='video-duration-values'
          key={caps.durations.values?.join(',')}
          defaultValue={caps.durations.values?.join(', ')}
          placeholder='5, 10, 15'
          onBlur={(event) =>
            changeCapabilities({
              durations: {
                ...caps.durations,
                values: event.target.value.trim()
                  ? event.target.value.split(',').map(Number)
                  : [],
              },
            })
          }
        />
        <FieldDescription>
          {t('Leave empty to use the duration range and step.')}
        </FieldDescription>
      </Field>
      <div className='grid gap-3 sm:grid-cols-2'>
        {(['min', 'max', 'step'] as const).map((key) => (
          <Field key={key}>
            <FieldLabel htmlFor={`video-duration-${key}`}>
              {t('Video seconds')} · {key}
            </FieldLabel>
            <Input
              id={`video-duration-${key}`}
              type='number'
              min='1'
              max='3600'
              value={caps.durations[key] ?? ''}
              onChange={(event) =>
                changeCapabilities({
                  durations: {
                    ...caps.durations,
                    [key]: Number(event.target.value),
                  },
                })
              }
            />
          </Field>
        ))}
        <Field>
          <FieldLabel htmlFor='video-default-duration'>
            {t('Default video seconds')}
          </FieldLabel>
          <Input
            id='video-default-duration'
            type='number'
            min='1'
            max='3600'
            value={caps.defaults.duration}
            onChange={(event) =>
              changeCapabilities({
                defaults: {
                  ...caps.defaults,
                  duration: Number(event.target.value),
                },
              })
            }
          />
        </Field>
      </div>
      <Field>
        <FieldLabel htmlFor='video-aspect-ratios'>
          {t('Aspect ratios')}
        </FieldLabel>
        <Input
          id='video-aspect-ratios'
          key={caps.aspect_ratios.join(',')}
          defaultValue={caps.aspect_ratios.join(', ')}
          onBlur={(event) =>
            changeCapabilities({
              aspect_ratios: event.target.value
                .split(',')
                .map((v) => v.trim())
                .filter(Boolean),
            })
          }
        />
      </Field>
      <Field>
        <FieldLabel htmlFor='video-default-ratio'>
          {t('Default aspect ratio')}
        </FieldLabel>
        <Input
          id='video-default-ratio'
          value={caps.defaults.aspect_ratio ?? ''}
          onChange={(event) =>
            changeCapabilities({
              defaults: { ...caps.defaults, aspect_ratio: event.target.value },
            })
          }
        />
      </Field>
      <div className='flex flex-wrap gap-4'>
        <label className='flex items-center gap-2 text-sm'>
          <Switch
            checked={caps.prompt.required}
            onCheckedChange={(required) =>
              changeCapabilities({ prompt: { ...caps.prompt, required } })
            }
          />
          {t('Prompt required')}
        </label>
        <label className='flex items-center gap-2 text-sm'>
          <Switch
            checked={caps.supports_audio}
            onCheckedChange={(checked) =>
              changeCapabilities({ supports_audio: checked })
            }
          />
          {t('Generate audio')}
        </label>
        <label className='flex items-center gap-2 text-sm'>
          <Switch
            checked={caps.supports_last_frame}
            onCheckedChange={(checked) =>
              changeCapabilities({ supports_last_frame: checked })
            }
          />
          {t('Return last frame')}
        </label>
      </div>
      {MEDIA_FIELDS.map((media) => {
        const configured = caps.media.find(
          (entry) => entry.field === media.field
        )
        return (
          <div key={media.field} className='space-y-2 rounded-lg border p-3'>
            <label className='flex items-center gap-2 text-sm'>
              <Switch
                checked={Boolean(configured)}
                onCheckedChange={(checked) =>
                  changeCapabilities({
                    media: checked
                      ? [
                          ...caps.media,
                          { ...media, min_items: 0, max_items: 1 },
                        ]
                      : caps.media.filter(
                          (entry) => entry.field !== media.field
                        ),
                  })
                }
              />
              {media.field}
            </label>
            {configured && (
              <div className='grid grid-cols-2 gap-2'>
                {(['min_items', 'max_items'] as const).map((key) => (
                  <Field key={key}>
                    <FieldLabel htmlFor={`${media.field}-${key}`}>
                      {t('Reference count')} · {key}
                    </FieldLabel>
                    <Input
                      id={`${media.field}-${key}`}
                      type='number'
                      min='0'
                      max='100'
                      value={configured[key]}
                      onChange={(event) =>
                        changeCapabilities({
                          media: caps.media.map((entry) =>
                            entry === configured
                              ? { ...entry, [key]: Number(event.target.value) }
                              : entry
                          ),
                        })
                      }
                    />
                  </Field>
                ))}
              </div>
            )}
          </div>
        )
      })}
      <details className='rounded-lg border p-3'>
        <summary className='cursor-pointer text-sm'>
          {t('Advanced video capabilities')}
        </summary>
        <FieldDescription>
          {t(
            'Edit standard media fields, defaults and optional protocol fields.'
          )}
        </FieldDescription>
        <JsonCodeEditor
          ariaLabel={t('Advanced video capabilities')}
          value={
            jsonDraft?.source === serialized ? jsonDraft.value : serialized
          }
          onChange={(raw) => {
            setJsonDraft({ source: serialized, value: raw })
            try {
              const parsed: VideoDefinition['capabilities'] = JSON.parse(raw)
              if (
                !parsed.prompt ||
                !parsed.defaults ||
                !parsed.durations ||
                !Array.isArray(parsed.resolutions) ||
                !Array.isArray(parsed.media) ||
                !Array.isArray(parsed.aspect_ratios)
              ) {
                throw new Error('Invalid capability')
              }
              const normalized = normalizeVideoDefinition({
                ...value,
                capabilities: parsed,
              })
              props.onChange(normalized)
              setJsonDraft({
                source: JSON.stringify(normalized.capabilities, null, 2),
                value: raw,
              })
              props.onValidityChange?.(true)
            } catch {
              props.onValidityChange?.(false)
            }
          }}
        />
      </details>
      {!props.value && (
        <Button
          type='button'
          variant='outline'
          onClick={() => props.onChange(defaultVideoDefinition())}
        >
          {t('Configure video model')}
        </Button>
      )}
    </div>
  )
}
