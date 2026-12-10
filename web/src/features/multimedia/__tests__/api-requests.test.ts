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
import { afterEach, beforeEach, test } from 'node:test'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { submitImageGeneration, uploadImage } from '../api'
import type { ImageGenerationRequest, MediaAsset } from '../types'

const originalAdapter = api.defaults.adapter

beforeEach(() => {
  useAuthStore.getState().auth.setBundle({
    access_token: 'image-owner-token',
    token_type: 'Bearer',
    access_expires_at: 4102444800,
    user: { id: 1, username: 'image-owner', role: 1 },
    session: {
      sid: 'image-owner-session',
      current: true,
      login_method: 'password',
      ip: '127.0.0.1',
      user_agent: 'test',
      created_at: 1,
      last_active_at: 1,
      expires_at: 4102444800,
    },
  })
})

afterEach(() => {
  api.defaults.adapter = originalAdapter
  useAuthStore.getState().auth.reset('idle')
})

test('authenticated image uploads send a multipart file with its original name, type and bytes', async () => {
  const file = new File(
    [new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])],
    'reference.png',
    { type: 'image/png' }
  )
  const asset: MediaAsset = {
    id: 'reference-1',
    kind: 'reference',
    name: file.name,
    mime_type: file.type,
    width: 1,
    height: 1,
    bytes: file.size,
    created_at: 1,
    expires_at: 4102444800,
  }
  api.defaults.adapter = async (config) => {
    assert.equal(config.url, '/api/multimedia/assets')
    assert.equal(config.headers.Authorization, 'Bearer image-owner-token')
    assert.equal(config.withCredentials, true)
    assert.ok(config.data instanceof FormData)
    assert.equal(config.headers.getContentType(), 'multipart/form-data')

    const multipart = new Response(config.data)
    assert.match(
      multipart.headers.get('Content-Type') || '',
      /^multipart\/form-data; boundary=/
    )
    const form = await multipart.formData()
    assert.deepEqual([...form.keys()], ['file'])
    const uploaded = form.get('file')
    assert.ok(uploaded instanceof File)
    assert.equal(uploaded.name, file.name)
    assert.equal(uploaded.type, file.type)
    assert.deepEqual(await uploaded.arrayBuffer(), await file.arrayBuffer())
    return {
      data: { success: true, data: asset },
      status: 200,
      statusText: 'OK',
      headers: {},
      config,
    }
  }

  assert.deepEqual(await uploadImage(file), asset)
})

test('image generation keeps authenticated JSON requests with reference IDs and advanced options', async () => {
  const request: ImageGenerationRequest = {
    model: 'gpt-image-2',
    prompt: 'A paper boat',
    n: 2,
    size: '1024x1024',
    quality: 'high',
    output_format: 'jpeg',
    output_compression: 0,
    references: ['reference-1'],
    request_key: 'image-request-1',
  }
  const job = { id: 'generation-1', status: 'queued' }
  api.defaults.adapter = async (config) => {
    assert.equal(config.url, '/api/multimedia/generations')
    assert.equal(config.headers.Authorization, 'Bearer image-owner-token')
    assert.equal(config.headers.getContentType(), 'application/json')
    assert.deepEqual(JSON.parse(config.data), request)
    return {
      data: { success: true, data: job },
      status: 202,
      statusText: 'Accepted',
      headers: {},
      config,
    }
  }

  assert.deepEqual(await submitImageGeneration(request), job)
})
