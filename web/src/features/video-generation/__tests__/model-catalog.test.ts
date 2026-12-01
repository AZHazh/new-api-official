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
import { afterEach, test } from 'node:test'

import { api } from '@/lib/api'

import { getVideoModels } from '../api'

const originalAdapter = api.defaults.adapter

afterEach(() => {
  api.defaults.adapter = originalAdapter
})

test('the catalog preserves stricter model upload limits and audio formats', async () => {
  api.defaults.adapter = async (config) => ({
    status: 200,
    statusText: 'OK',
    headers: {},
    config,
    data: {
      success: true,
      data: {
        group: 'default',
        upload: { max_bytes: 50 * 1024 * 1024 },
        models: [
          {
            id: 'minimax-h3-comfyui-max',
            upstream_pricing: true,
            capabilities: {
              reference_style: 'picture',
              media: [
                {
                  type: 'image',
                  field: 'images',
                  min_items: 0,
                  max_items: 9,
                  max_size_bytes: 20 * 1024 * 1024,
                },
                {
                  type: 'audio',
                  field: 'metadata.audio_urls',
                  min_items: 0,
                  max_items: 3,
                  max_size_bytes: 10 * 1024 * 1024,
                  accept: 'audio/mpeg,audio/wav,.mp3,.wav',
                },
              ],
            },
          },
        ],
      },
    },
  })

  const catalog = await getVideoModels()
  assert.equal(catalog.models.length, 1)
  assert.equal(catalog.models[0].media[0].maxSizeBytes, 20 * 1024 * 1024)
  assert.equal(catalog.models[0].media[1].maxSizeBytes, 10 * 1024 * 1024)
  assert.equal(
    catalog.models[0].media[1].accept,
    'audio/mpeg,audio/wav,.mp3,.wav'
  )
})
