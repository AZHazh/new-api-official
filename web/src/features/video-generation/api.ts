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
import { isAxiosError } from 'axios'

import { api, getFreshAuthHeaders } from '@/lib/api'

import { normalizeVideoModel, normalizeVideoTask } from './lib/video-logic'
import type {
  VideoGenerationPayload,
  VideoModelsCatalog,
  VideoSubmissionResult,
  VideoTaskPage,
} from './types'

type UnknownRecord = Record<string, unknown>

export type VideoPriceEstimate = {
  quote_token?: string
  group?: string
  pricing_version?: number
  seconds?: number
  reserved_amount?: number
  estimate_available: boolean
  amount?: number
  approximate: boolean
  range?: { low: number; high: number }
}

export async function estimateVideoGeneration(
  payload: VideoGenerationPayload,
  signal?: AbortSignal
): Promise<VideoPriceEstimate> {
  const response = await api.post('/pg/video/generations/estimate', payload, {
    signal,
    skipErrorHandler: true,
  })
  const quote = unwrapResponse(response.data)
  if (!isRecord(quote)) throw new Error('Invalid price estimate')
  if (quote.estimate_available !== true) {
    return { estimate_available: false, approximate: true }
  }
  if (
    quote.currency !== 'USD' ||
    typeof quote.amount !== 'number' ||
    !Number.isFinite(quote.amount) ||
    quote.amount < 0
  ) {
    throw new Error('Invalid price estimate')
  }
  const range = isRecord(quote.range) ? quote.range : undefined
  return {
    estimate_available: true,
    amount: quote.amount,
    quote_token:
      typeof quote.quote_token === 'string' ? quote.quote_token : undefined,
    group: typeof quote.group === 'string' ? quote.group : undefined,
    pricing_version:
      typeof quote.pricing_version === 'number'
        ? quote.pricing_version
        : undefined,
    seconds: typeof quote.seconds === 'number' ? quote.seconds : undefined,
    reserved_amount:
      typeof quote.reserved_amount === 'number'
        ? quote.reserved_amount
        : undefined,
    approximate: quote.approximate === true,
    ...(range && typeof range.low === 'number' && typeof range.high === 'number'
      ? { range: { low: range.low, high: range.high } }
      : {}),
  }
}

function isRecord(value: unknown): value is UnknownRecord {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

function unwrapResponse(value: unknown): unknown {
  if (!isRecord(value)) return value
  if (value.success === false) {
    throw new Error(
      typeof value.message === 'string' ? value.message : 'Request failed'
    )
  }
  return value.data ?? value
}

function stringValue(...values: unknown[]): string | undefined {
  for (const value of values) {
    if (typeof value === 'string' && value.trim()) return value.trim()
  }
  return undefined
}

function stringArray(value: unknown): string[] {
  if (Array.isArray(value)) {
    return value.filter(
      (item): item is string =>
        typeof item === 'string' && item.trim().length > 0
    )
  }
  if (isRecord(value)) return Object.keys(value)
  return []
}

export async function optimizeVideoPrompt(
  prompt: string,
  group?: string,
  signal?: AbortSignal
): Promise<string> {
  const response = await api.post(
    '/api/video-generation/optimize',
    { prompt, ...(group ? { group } : {}) },
    { signal, skipErrorHandler: true }
  )
  const payload = unwrapResponse(response.data)
  if (!isRecord(payload) || typeof payload.prompt !== 'string') {
    throw new Error('Prompt optimizer returned no text')
  }
  return payload.prompt.trim()
}

export async function getVideoModels(
  group?: string
): Promise<VideoModelsCatalog> {
  const response = await api.get('/api/video-generation/models', {
    params: group ? { group } : undefined,
    skipErrorHandler: true,
  })
  const payload = unwrapResponse(response.data)
  const record = isRecord(payload) ? payload : {}
  let rawModels: unknown[] = []
  if (Array.isArray(payload)) {
    rawModels = payload
  } else if (Array.isArray(record.models)) {
    rawModels = record.models
  } else if (Array.isArray(record.items)) {
    rawModels = record.items
  }
  const upload = isRecord(record.upload) ? record.upload : {}
  const uploadMaxBytes = Number(upload.max_bytes)
  const maxUploadBytes =
    Number.isFinite(uploadMaxBytes) && uploadMaxBytes > 0
      ? uploadMaxBytes
      : undefined
  const catalogGroup = stringValue(record.group, group)
  const models = rawModels
    .map(normalizeVideoModel)
    .filter((model): model is NonNullable<typeof model> => model !== null)
    .filter((model) => model.available)
    .map((model) => ({
      ...model,
      defaultGroup: catalogGroup,
      groups: catalogGroup ? [catalogGroup] : model.groups,
      media: model.media.map((requirement) => ({
        ...requirement,
        maxSizeBytes: Math.min(
          maxUploadBytes ?? requirement.maxSizeBytes,
          requirement.maxSizeBytes
        ),
      })),
    }))
  const responseGroups = stringArray(record.groups)
  const modelGroups = models.flatMap((model) => model.groups)
  const groups = [...new Set([...responseGroups, ...modelGroups])]
  return {
    models,
    groups,
    defaultGroup: catalogGroup,
    estimateIsMaximum: record.estimate_is_maximum === true,
  }
}

export async function uploadVideoAsset(
  file: File,
  group: string | undefined,
  onProgress: (progress: number) => void,
  signal?: AbortSignal,
  model?: string
): Promise<string> {
  let uploadFile: Blob = file
  let uploadFilename = file.name
  // Downloads may carry the wrong image suffix or MIME. Match both to the
  // supported file signature before the server validates the multipart part.
  if (/\.(jpe?g|png|webp)$/i.test(file.name)) {
    const header = new Uint8Array(await file.slice(0, 16).arrayBuffer())
    let imageType:
      | { mime: string; extension: string; suffix: RegExp }
      | undefined
    if (header[0] === 0xff && header[1] === 0xd8 && header[2] === 0xff) {
      imageType = { mime: 'image/jpeg', extension: '.jpg', suffix: /\.jpe?g$/i }
    } else if (
      header[0] === 0x89 &&
      header[1] === 0x50 &&
      header[2] === 0x4e &&
      header[3] === 0x47 &&
      header[4] === 0x0d &&
      header[5] === 0x0a &&
      header[6] === 0x1a &&
      header[7] === 0x0a
    ) {
      imageType = { mime: 'image/png', extension: '.png', suffix: /\.png$/i }
    } else if (
      header.length >= 16 &&
      String.fromCharCode(...header.slice(0, 4)) === 'RIFF' &&
      String.fromCharCode(...header.slice(8, 12)) === 'WEBP' &&
      ['VP8 ', 'VP8L', 'VP8X'].includes(
        String.fromCharCode(...header.slice(12, 16))
      )
    ) {
      imageType = { mime: 'image/webp', extension: '.webp', suffix: /\.webp$/i }
    }
    if (imageType) {
      uploadFilename = imageType.suffix.test(file.name)
        ? file.name
        : file.name.replace(/\.[^.]+$/, imageType.extension)
      uploadFile = file.slice(0, file.size, imageType.mime)
    }
  }
  const body = new FormData()
  body.append('file', uploadFile, uploadFilename)
  const response = await api.post('/pg/files/upload', body, {
    params: { ...(group ? { group } : {}), ...(model ? { model } : {}) },
    signal,
    skipErrorHandler: true,
    onUploadProgress: (event) => {
      if (!event.total) return
      onProgress(Math.min(99, Math.round((event.loaded / event.total) * 100)))
    },
  })
  const payload = unwrapResponse(response.data)
  const record = isRecord(payload) ? payload : {}
  const nestedFile = isRecord(record.file) ? record.file : {}
  const url = stringValue(
    record.url,
    record.file_url,
    record.download_url,
    nestedFile.url
  )
  if (!url) throw new Error('Upload response did not include a file URL')
  onProgress(100)
  return url
}

export async function submitVideoGeneration(
  payload: VideoGenerationPayload,
  quoteToken?: string
): Promise<VideoSubmissionResult> {
  // The video page can stay open longer than the short-lived dashboard access
  // token. Refresh it immediately before submitting so an expired token is
  // never used for the task-creation request.
  const headers = await getFreshAuthHeaders()
  const response = await api
    .post('/pg/video/generations', payload, {
      headers: {
        ...headers,
        ...(quoteToken ? { 'X-Video-Price-Quote': quoteToken } : {}),
      },
      skipErrorHandler: true,
    })
    .catch((error: unknown) => {
      if (
        isAxiosError(error) &&
        error.response?.headers['x-video-submission-status'] ===
          'submit_pending'
      ) {
        const taskId = error.response.headers['x-task-id']
        if (typeof taskId === 'string' && taskId) {
          return { data: { id: taskId, status: 'SUBMIT_PENDING' } }
        }
      }
      throw error
    })
  const data = unwrapResponse(response.data)
  const record = isRecord(data) ? data : {}
  const nestedTask = isRecord(record.task) ? record.task : {}
  return {
    taskId: stringValue(
      record.task_id,
      record.id,
      nestedTask.task_id,
      nestedTask.id
    ),
    status: stringValue(record.status, nestedTask.status),
    raw: data,
  }
}

export async function getVideoTasks(): Promise<VideoTaskPage> {
  const historyStartTimestamp = Math.floor(
    (Date.now() - 7 * 24 * 60 * 60 * 1_000) / 1_000
  )
  const response = await api.get('/api/task/self', {
    params: {
      p: 1,
      page_size: 100,
      actions: 'seedance_video,seedance_midjourney_video',
      source: 'dashboard',
      start_timestamp: historyStartTimestamp,
    },
    disableDuplicate: true,
    skipErrorHandler: true,
  })
  const payload = unwrapResponse(response.data)
  const record = isRecord(payload) ? payload : {}
  let rawItems: unknown[] = []
  if (Array.isArray(record.items)) {
    rawItems = record.items
  } else if (Array.isArray(payload)) {
    rawItems = payload
  }
  const items = rawItems.flatMap((item) => {
    const task = normalizeVideoTask(item)
    if (!task) return []
    if (task.contentUrls.length <= 1) return [task]
    return task.contentUrls.map((contentUrl, outputIndex) => ({
      ...task,
      id: `${task.id}:${outputIndex}`,
      contentUrl,
      outputIndex,
    }))
  })
  const totalValue = Number(record.total)
  return {
    items,
    total: Number.isFinite(totalValue) ? totalValue : items.length,
  }
}
