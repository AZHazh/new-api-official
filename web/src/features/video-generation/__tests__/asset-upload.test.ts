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

import { uploadVideoAsset } from '../api'

const originalAdapter = api.defaults.adapter

afterEach(() => {
  api.defaults.adapter = originalAdapter
})

test('reference images upload with their detected format while retaining file contents', async () => {
  const png = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
  const jpeg = new Uint8Array([0xff, 0xd8, 0xff, 0xe0])
  for (const sample of [
    {
      data: png,
      name: '111.jpg',
      type: 'image/jpeg',
      expectedName: '111.png',
      expectedType: 'image/png',
    },
    {
      data: jpeg,
      name: 'reference.jpeg',
      type: 'image/jfif',
      expectedName: 'reference.jpeg',
      expectedType: 'image/jpeg',
    },
    {
      data: 'RIFF0000WEBPVP8X',
      name: '111.jpg',
      type: 'image/jpeg',
      expectedName: '111.webp',
      expectedType: 'image/webp',
    },
    {
      data: 'unsupported image content',
      name: '111.jpg',
      type: 'image/jpeg',
      expectedName: '111.jpg',
      expectedType: 'image/jpeg',
    },
    {
      data: png,
      name: 'reference.mp4',
      type: 'video/mp4',
      expectedName: 'reference.mp4',
      expectedType: 'video/mp4',
    },
  ]) {
    const file = new File([sample.data], sample.name, { type: sample.type })
    api.defaults.adapter = async (config) => {
      const multipart = config.data as FormData
      const body = await new Response(multipart).text()
      assert.ok(body.includes(`filename="${sample.expectedName}"`))
      assert.ok(body.includes(`Content-Type: ${sample.expectedType}`))
      const uploaded = multipart.get('file') as File
      assert.deepEqual(await uploaded.arrayBuffer(), await file.arrayBuffer())
      return {
        data: { success: true, data: { url: 'https://cdn.example/reference' } },
        status: 200,
        statusText: 'OK',
        headers: {},
        config,
      }
    }

    assert.equal(
      await uploadVideoAsset(file, 'default', () => {}),
      'https://cdn.example/reference'
    )
  }
})
