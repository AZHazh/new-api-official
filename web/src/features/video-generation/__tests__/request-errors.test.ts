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

import { AxiosError } from 'axios'

import { getVideoGenerationErrorMessage } from '../lib/video-errors'

test('an upload relay error shows the provider message instead of the HTTP status', () => {
  const error = new AxiosError('Request failed with status code 502')
  error.response = {
    data: {
      error: { message: 'The upload service is temporarily unavailable.' },
    },
    status: 502,
    statusText: 'Bad Gateway',
    headers: {},
    config: { headers: {} } as NonNullable<typeof error.config>,
  }

  assert.equal(
    getVideoGenerationErrorMessage(error),
    'The upload service is temporarily unavailable.'
  )
})

test('an estimate dashboard error shows the server validation message', () => {
  const error = new AxiosError('Request failed with status code 400')
  error.response = {
    data: { success: false, message: 'Unsupported resolution for this model.' },
    status: 400,
    statusText: 'Bad Request',
    headers: {},
    config: { headers: {} } as NonNullable<typeof error.config>,
  }

  assert.equal(
    getVideoGenerationErrorMessage(error),
    'Unsupported resolution for this model.'
  )
})

test('network errors retain their message and unknown errors use the caller fallback', () => {
  assert.equal(
    getVideoGenerationErrorMessage(new Error('Network Error')),
    'Network Error'
  )
  assert.equal(
    getVideoGenerationErrorMessage({ response: { data: {} } }),
    undefined
  )
})
