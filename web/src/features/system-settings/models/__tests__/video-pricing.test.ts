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
import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  applyResolutionSelections,
  getEffectiveResolutionSelections,
  getPreferredSyncField,
  type ResolutionSelection,
} from '../upstream-ratio-sync-helpers'
import {
  defaultVideoDefinition,
  parseVideoCatalog,
  validateSecondPricing,
} from '../video-model-config'

test('a new model keeps its own per-resolution prices and rejects incomplete pricing', () => {
  const video = defaultVideoDefinition()
  video.capabilities.resolutions = ['768p', '1088p']
  video.second_prices = { '768p': 0.2 }
  assert.equal(validateSecondPricing(video), false)
  video.second_prices['1088p'] = 0.3
  assert.equal(validateSecondPricing(video), true)
  const catalog = parseVideoCatalog(
    JSON.stringify({ version: 7, models: { 'unregistered-video-v9': video } })
  )
  assert.equal(catalog.version, 7)
  assert.deepEqual(catalog.models['unregistered-video-v9'].second_prices, {
    '768p': 0.2,
    '1088p': 0.3,
  })
  for (const price of [0, -1, Number.NaN, Number.POSITIVE_INFINITY]) {
    video.second_prices['768p'] = price
    assert.equal(validateSecondPricing(video), false)
  }
})

test('server templates with omitted arrays remain editable without losing defaults', () => {
  const video = defaultVideoDefinition()
  const payload = {
    ...structuredClone(video),
    capabilities: {
      ...structuredClone(video.capabilities),
      media: null,
      advanced_fields: null,
      durations: { ...video.capabilities.durations, values: null },
    },
  }
  const catalog = parseVideoCatalog(
    JSON.stringify({ version: 8, models: { custom: payload } })
  )
  assert.deepEqual(catalog.models.custom.capabilities.media, [])
  assert.deepEqual(catalog.models.custom.capabilities.advanced_fields, [])
  assert.deepEqual(catalog.models.custom.capabilities.durations.values, [])
  assert.equal(catalog.models.custom.capabilities.defaults.duration, 5)
})

test('video price sync replaces other modes only for the selected model', () => {
  const video = JSON.stringify(defaultVideoDefinition())
  const videoSelection: ResolutionSelection = {
    model: 'video',
    ratioType: 'video_models',
    value: video,
    sourceName: 'provider',
  }
  const priceSelection: ResolutionSelection = {
    model: 'video',
    ratioType: 'model_price',
    value: 2,
    sourceName: 'legacy',
  }
  const differences = {}
  const current = {
    video: { model_price: 1, billing_mode: 'tiered_expr', billing_expr: 'p' },
    chat: { model_ratio: 1 },
  }
  const next = applyResolutionSelections(current, differences, [videoSelection])
  assert.deepEqual(next.video, { video_models: video })
  assert.deepEqual(next.chat, current.chat)
  assert.deepEqual(current.video, {
    model_price: 1,
    billing_mode: 'tiered_expr',
    billing_expr: 'p',
  })
  assert.deepEqual(
    applyResolutionSelections(next, differences, [priceSelection]).video,
    { model_price: 2 }
  )
  assert.deepEqual(
    getEffectiveResolutionSelections(differences, [
      priceSelection,
      videoSelection,
    ]),
    [videoSelection]
  )
  assert.deepEqual(
    getEffectiveResolutionSelections(differences, [
      videoSelection,
      priceSelection,
    ]),
    [priceSelection]
  )
})

test('a source with second pricing cannot silently replace it with a residual expression', () => {
  const entry = (value: string) => ({
    current: null,
    upstreams: { provider: value },
    confidence: {},
  })
  const differences = { video_models: entry('{}'), billing_expr: entry('p') }
  assert.equal(
    getPreferredSyncField(differences, 'video_models', 'provider'),
    'video_models'
  )
  assert.equal(
    getPreferredSyncField(differences, 'model_price', 'provider'),
    'video_models'
  )
})
