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
import { after, afterEach, test } from 'node:test'

import { Window } from 'happy-dom'

import type { VideoGenerationStudioState } from '../hooks/use-video-generation-studio'

const dom = new Window({ url: 'https://video.example/' })
const originalGlobals = new Map<string, PropertyDescriptor | undefined>()
for (const key of [
  'window',
  'document',
  'navigator',
  'HTMLElement',
  'HTMLButtonElement',
  'SVGElement',
  'Node',
  'Element',
  'Event',
  'MutationObserver',
  'ResizeObserver',
  'getComputedStyle',
  'localStorage',
] as const) {
  originalGlobals.set(key, Object.getOwnPropertyDescriptor(globalThis, key))
  Object.defineProperty(globalThis, key, {
    configurable: true,
    value: dom[key],
  })
}
originalGlobals.set(
  'IS_REACT_ACT_ENVIRONMENT',
  Object.getOwnPropertyDescriptor(globalThis, 'IS_REACT_ACT_ENVIRONMENT')
)
Object.defineProperty(globalThis, 'IS_REACT_ACT_ENVIRONMENT', {
  configurable: true,
  value: true,
})

const { act } = await import('react')
const { createRoot } = await import('react-dom/client')
const { createInstance } = await import('i18next')
const { I18nextProvider, initReactI18next } = await import('react-i18next')
const { GenerationComposer } = await import('../components/generation-composer')
const { normalizeVideoModel } = await import('../lib/video-logic')
const { formatBillingCurrencyFromUSD } = await import('@/lib/currency')
const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: {} } },
  fallbackLng: false,
})
const roots: ReturnType<typeof createRoot>[] = []

afterEach(async () => {
  await act(async () => {
    for (const root of roots.splice(0)) root.unmount()
  })
  document.body.innerHTML = ''
})

after(() => {
  dom.close()
  for (const [key, descriptor] of originalGlobals) {
    if (descriptor) Object.defineProperty(globalThis, key, descriptor)
    else Reflect.deleteProperty(globalThis, key)
  }
})

async function renderPricing(
  overrides: Partial<VideoGenerationStudioState>
): Promise<HTMLDivElement> {
  const model = normalizeVideoModel({
    id: 'minimax-h3-ow-t2v',
    upstream_pricing: true,
    capabilities: { prompt: { supported: true, required: true } },
  })
  assert.ok(model)
  const studio: VideoGenerationStudioState = {
    models: [model],
    modelsError: null,
    modelsLoading: false,
    refetchModels: async () => {
      throw new Error('Unexpected model refresh')
    },
    selectedModel: model,
    selectedModelName: model.modelName,
    selectModel: () => {},
    group: 'default',
    groups: ['default'],
    changeGroup: () => {},
    estimateIsMaximum: false,
    estimatingPrice: false,
    values: { prompt: 'A bird flies over the sea' },
    changeField: () => {},
    assets: [],
    addFiles: () => {},
    removeAsset: () => {},
    retryAsset: () => {},
    requestCount: 1,
    changeRequestCount: () => {},
    estimatedPrice: null,
    estimateError: undefined,
    estimateValidationIssue: null,
    estimatedPriceRange: undefined,
    validationIssue: null,
    generate: () => {},
    submitting: false,
    hasActiveUploads: false,
    tasks: [],
    tasksError: null,
    tasksLoading: false,
    tasksFetching: false,
    refetchTasks: async () => {
      throw new Error('Unexpected task refresh')
    },
    reuseTask: () => {},
    hideTask: () => {},
    clearHistory: () => {},
    ...overrides,
  }
  const container = document.createElement('div')
  document.body.append(container)
  const root = createRoot(container)
  roots.push(root)
  await act(async () => {
    root.render(
      <I18nextProvider i18n={i18n}>
        <GenerationComposer studio={studio} onOpenModels={() => {}} />
      </I18nextProvider>
    )
  })
  return container
}

function generateButton(container: ParentNode): HTMLButtonElement {
  const button = [
    ...container.querySelectorAll<HTMLButtonElement>('button'),
  ].find((element) => element.textContent === 'Generate video')
  assert.ok(button)
  return button
}

test('pending or unavailable quotes disable generation and explain the price state', async () => {
  for (const pending of [true, false]) {
    const container = await renderPricing({ estimatingPrice: pending })

    assert.equal(generateButton(container).disabled, true)
    assert.ok(
      container.textContent?.includes(
        pending ? 'Estimating cost…' : 'Unable to estimate'
      )
    )
  }
})

test('a zero quote permits generation and preserves the submit callback', async () => {
  let submitted = false
  const container = await renderPricing({
    estimatedPrice: 0,
    generate: () => {
      submitted = true
    },
  })
  const button = generateButton(container)

  assert.equal(button.disabled, false)
  assert.ok(container.textContent?.includes(formatBillingCurrencyFromUSD(0)))
  await act(async () => button.click())
  assert.equal(submitted, true)
})

test('an approximate quote shows its range and enables generation', async () => {
  const container = await renderPricing({
    estimatedPrice: 0.3,
    estimatedPriceRange: { low: 0.2, high: 0.5 },
  })
  const options = { digitsLarge: 4, digitsSmall: 6, abbreviate: false }
  const expectedRange = `${formatBillingCurrencyFromUSD(0.2, options)} – ${formatBillingCurrencyFromUSD(0.5, options)}`

  assert.ok(container.textContent?.includes(expectedRange))
  assert.equal(generateButton(container).disabled, false)
})

test('an unavailable estimate explains the reason and keeps generation disabled', async () => {
  const message =
    'The provider cannot estimate this request. Try another model or different settings.'
  const container = await renderPricing({ estimateError: message })

  assert.equal(generateButton(container).disabled, true)
  assert.equal(container.querySelector('[role="alert"]')?.textContent, message)
})

test('failed reference uploads display the server reason on the asset card', async () => {
  const message = 'The upload service is temporarily unavailable.'
  const model = normalizeVideoModel({
    id: 'hailuo-h3-global-multi',
    upstream_pricing: true,
    capabilities: {
      media: [{ type: 'image', field: 'images', min_items: 0, max_items: 9 }],
    },
  })
  assert.ok(model)
  const requirement = model.media[0]
  assert.ok(requirement)
  const container = await renderPricing({
    selectedModel: model,
    assets: [
      {
        id: 'failed-reference',
        kind: 'image',
        requirementId: requirement.id,
        file: new File(['image'], 'reference.jpg', { type: 'image/jpeg' }),
        previewUrl: 'blob:reference',
        status: 'failed',
        progress: 0,
        error: message,
      },
    ],
  })

  assert.equal(container.querySelector('p[title]')?.textContent, message)
})
