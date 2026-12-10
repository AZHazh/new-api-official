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
import { api } from '@/lib/api'

export const EMPTY_VIDEO_CATALOG = '{"version":0,"models":{}}'

export type VideoDefinition = {
  protocol: 'videos' | 'legacy_video' | 'minimax_native' | 'inherit'
  billing_mode?: '' | 'per_second'
  second_prices?: Record<string, number>
  capabilities: {
    prompt: { supported: boolean; required: boolean; max_length: number }
    resolutions: string[]
    aspect_ratios: string[]
    durations: {
      supported: boolean
      min?: number
      max?: number
      step?: number
      values: number[]
    }
    defaults: {
      duration: number
      resolution: string
      aspect_ratio?: string
      generate_audio?: boolean
      return_last_frame?: boolean
      batch_size?: number
    }
    media: Array<{
      type: 'image' | 'video' | 'audio'
      field: string
      role?: string
      min_items: number
      max_items: number
      accept?: string
      max_size_bytes?: number
      max_total_size_bytes?: number
    }>
    supports_audio: boolean
    supports_last_frame: boolean
    batch_sizes: number[]
    advanced_fields: Array<{
      name: string
      path: string
      widget: string
      required: boolean
      options?: string[]
      minimum?: number
      maximum?: number
      step?: number
      default_value?: unknown
    }>
    requirements: string[]
    reference_style?: string
  }
}

export type VideoCatalog = {
  version: number
  models: Record<string, VideoDefinition>
}

export function parseVideoCatalog(raw?: string): VideoCatalog {
  const value: VideoCatalog = JSON.parse(raw || EMPTY_VIDEO_CATALOG)
  return {
    version: value.version ?? 0,
    models: Object.fromEntries(
      Object.entries(value.models ?? {}).map(([name, definition]) => [
        name,
        normalizeVideoDefinition(definition),
      ])
    ),
  }
}

export function normalizeVideoDefinition(
  value: VideoDefinition
): VideoDefinition {
  const caps = value.capabilities
  return {
    ...value,
    capabilities: {
      ...caps,
      resolutions: caps.resolutions ?? [],
      aspect_ratios: caps.aspect_ratios ?? [],
      media: caps.media ?? [],
      batch_sizes: caps.batch_sizes ?? [],
      advanced_fields: caps.advanced_fields ?? [],
      requirements: caps.requirements ?? [],
      durations: { ...caps.durations, values: caps.durations.values ?? [] },
    },
  }
}

export function defaultVideoDefinition(): VideoDefinition {
  return {
    protocol: 'videos',
    billing_mode: 'per_second',
    second_prices: {},
    capabilities: {
      prompt: { supported: true, required: true, max_length: 20480 },
      resolutions: ['720p'],
      aspect_ratios: ['16:9', '9:16', '1:1'],
      durations: { supported: true, min: 1, max: 15, step: 1, values: [] },
      defaults: { duration: 5, resolution: '720p', aspect_ratio: '16:9' },
      media: [
        { type: 'image', field: 'images', min_items: 0, max_items: 3 },
        {
          type: 'video',
          field: 'metadata.video_urls',
          min_items: 0,
          max_items: 3,
        },
        {
          type: 'audio',
          field: 'metadata.audio_urls',
          min_items: 0,
          max_items: 3,
        },
      ],
      supports_audio: false,
      supports_last_frame: false,
      batch_sizes: [1],
      advanced_fields: [],
      requirements: [],
    },
  }
}

export function validateSecondPricing(
  value: VideoDefinition | undefined
): boolean {
  if (!value || !value.capabilities.resolutions.length) return false
  const resolutions = value.capabilities.resolutions
  if (
    new Set(resolutions).size !== resolutions.length ||
    resolutions.some(
      (resolution) =>
        !resolution || resolution !== resolution.trim().toLowerCase()
    )
  ) {
    return false
  }
  return value.capabilities.resolutions.every((resolution) => {
    const price = value.second_prices?.[resolution]
    return typeof price === 'number' && Number.isFinite(price) && price > 0
  })
}

export async function getVideoConfig(): Promise<{
  data: VideoCatalog
  templates: Record<string, VideoDefinition>
}> {
  const response = await api.get('/api/option/video-models')
  if (!response.data.success) throw new Error(response.data.message)
  return {
    data: parseVideoCatalog(JSON.stringify(response.data.data)),
    templates: Object.fromEntries(
      Object.entries(
        response.data.templates as Record<string, VideoDefinition>
      ).map(([name, value]) => [name, normalizeVideoDefinition(value)])
    ),
  }
}

export async function savePricingOptions(
  values: Record<string, string>
): Promise<void> {
  const response = await api.put('/api/option/model-pricing', values)
  if (!response.data.success) throw new Error(response.data.message)
}
