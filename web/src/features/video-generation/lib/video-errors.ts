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
export function getVideoGenerationErrorMessage(
  error: unknown
): string | undefined {
  if (error && typeof error === 'object') {
    const response = 'response' in error ? error.response : undefined
    const data =
      response && typeof response === 'object' && 'data' in response
        ? response.data
        : undefined
    if (data && typeof data === 'object') {
      const upstreamError = 'error' in data ? data.error : undefined
      if (
        upstreamError &&
        typeof upstreamError === 'object' &&
        'message' in upstreamError
      ) {
        const message = upstreamError.message
        if (typeof message === 'string' && message.trim()) return message
      }
      const message = 'message' in data ? data.message : undefined
      if (typeof message === 'string' && message.trim()) return message
    }
  }
  return error instanceof Error && error.message.trim()
    ? error.message
    : undefined
}
