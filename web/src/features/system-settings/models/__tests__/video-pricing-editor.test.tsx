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

import type { VideoDefinition } from '../video-model-config'

const dom = new Window({ url: 'https://settings.example/' })
const originalGlobals = new Map<string, PropertyDescriptor | undefined>()
for (const key of [
  'window',
  'document',
  'navigator',
  'HTMLElement',
  'HTMLInputElement',
  'HTMLSelectElement',
  'HTMLButtonElement',
  'HTMLTextAreaElement',
  'SVGElement',
  'Node',
  'Element',
  'Event',
  'FocusEvent',
  'KeyboardEvent',
  'MutationObserver',
  'ResizeObserver',
  'getComputedStyle',
  'requestAnimationFrame',
  'cancelAnimationFrame',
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

const { act, useState } = await import('react')
const { createRoot } = await import('react-dom/client')
const { QueryClient, QueryClientProvider } =
  await import('@tanstack/react-query')
const { createInstance } = await import('i18next')
const { I18nextProvider, initReactI18next } = await import('react-i18next')
const { VideoPricingEditor } = await import('../video-pricing-editor')
const { defaultVideoDefinition, validateSecondPricing } =
  await import('../video-model-config')
const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  fallbackLng: false,
  resources: { en: { translation: {} } },
})
const fixtures: Array<{
  root: ReturnType<typeof createRoot>
  client: InstanceType<typeof QueryClient>
}> = []

afterEach(async () => {
  await act(async () => {
    for (const fixture of fixtures.splice(0)) {
      fixture.root.unmount()
      fixture.client.clear()
    }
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

async function renderVideoEditor(
  initial = defaultVideoDefinition(),
  templates: Record<string, VideoDefinition> = {}
) {
  const container = document.createElement('div')
  document.body.append(container)
  const root = createRoot(container)
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity } },
  })
  client.setQueryData(['video-model-config'], {
    templates,
    data: { version: 0, models: {} },
  })
  fixtures.push({ root, client })
  let value = initial
  const changes: VideoDefinition[] = []

  function VideoEditorFixture() {
    const [current, setCurrent] = useState(initial)
    return (
      <VideoPricingEditor
        value={current}
        onChange={(next) => {
          value = next
          changes.push(next)
          setCurrent(next)
        }}
      />
    )
  }

  await act(async () => {
    root.render(
      <QueryClientProvider client={client}>
        <I18nextProvider i18n={i18n}>
          <VideoEditorFixture />
        </I18nextProvider>
      </QueryClientProvider>
    )
  })

  return {
    container,
    changes,
    get value() {
      return value
    },
    control<T extends HTMLElement>(label: string): T {
      const labelledSwitch = [
        ...container.querySelectorAll<HTMLElement>('[role="switch"]'),
      ].find((entry) => entry.getAttribute('aria-label') === label)
      if (labelledSwitch) return labelledSwitch as T
      const fieldLabel = [
        ...container.querySelectorAll<HTMLLabelElement>('label'),
      ].find((entry) => entry.textContent?.trim() === label)
      assert.ok(fieldLabel, `Missing label: ${label}`)
      const control = container.querySelector<HTMLElement>(
        `[id="${fieldLabel.htmlFor}"]`
      )
      assert.ok(control, `Missing control: ${label}`)
      return control as T
    },
    button(label: string): HTMLButtonElement {
      const button = [...container.querySelectorAll('button')].find(
        (entry) =>
          entry.getAttribute('aria-label') === label ||
          entry.textContent?.trim() === label
      )
      assert.ok(button, `Missing button: ${label}`)
      return button
    },
  }
}

async function enterValue(
  input: HTMLInputElement,
  value: string
): Promise<void> {
  await act(async () => {
    const setter = Object.getOwnPropertyDescriptor(
      dom.HTMLInputElement.prototype,
      'value'
    )?.set
    assert.ok(setter)
    setter.call(input, value)
    input.dispatchEvent(
      new dom.Event('input', { bubbles: true }) as unknown as Event
    )
  })
}

test('editing and adding numeric resolutions keeps prices, focus and the selected default', async () => {
  const definition = defaultVideoDefinition()
  definition.capabilities.resolutions = ['480p', '768p']
  definition.capabilities.defaults.resolution = '768p'
  definition.second_prices = { '480p': 0.05, '768p': 0.07 }
  const editor = await renderVideoEditor(definition)
  const resolution = editor.control<HTMLInputElement>('Resolution 1')
  assert.equal(resolution.value, '480')
  resolution.focus()
  await enterValue(resolution, '72')
  await enterValue(resolution, '720')
  assert.equal(document.activeElement, resolution)
  assert.deepEqual(editor.value.second_prices, { '720p': 0.05, '768p': 0.07 })
  assert.equal(editor.value.capabilities.defaults.resolution, '768p')

  await act(async () => editor.button('Add resolution').click())
  assert.equal(validateSecondPricing(editor.value), false)
  await enterValue(editor.control<HTMLInputElement>('Resolution 3'), '1080')
  await enterValue(editor.control<HTMLInputElement>('USD per second 3'), '0.15')
  assert.deepEqual(editor.value.capabilities.resolutions, [
    '720p',
    '768p',
    '1080p',
  ])
  assert.deepEqual(editor.value.second_prices, {
    '720p': 0.05,
    '768p': 0.07,
    '1080p': 0.15,
  })
  assert.equal(validateSecondPricing(editor.value), true)
  assert.deepEqual(
    editor.value.capabilities.durations,
    definition.capabilities.durations
  )
  assert.deepEqual(
    editor.value.capabilities.media,
    definition.capabilities.media
  )
})

test('removing a selected default resolution removes its price and selects the first remaining option', async () => {
  const definition = defaultVideoDefinition()
  definition.capabilities.resolutions = ['480p', '1080p']
  definition.second_prices = { '480p': 0.05, '1080p': 0.1 }
  definition.capabilities.defaults.resolution = '480p'
  const editor = await renderVideoEditor(definition)
  const select = editor.control<HTMLSelectElement>('Default resolution')
  await act(async () => {
    select.value = '1080p'
    select.dispatchEvent(
      new dom.Event('change', { bubbles: true }) as unknown as Event
    )
  })
  assert.equal(editor.value.capabilities.defaults.resolution, '1080p')
  await act(async () => editor.button('Remove resolution 2').click())
  assert.deepEqual(editor.value.second_prices, { '480p': 0.05 })
  assert.equal(editor.value.capabilities.defaults.resolution, '480p')
  assert.equal(select.value, '480p')
})

test('duplicate resolution drafts block saving and retain both prices after correction', async () => {
  const definition = defaultVideoDefinition()
  definition.capabilities.resolutions = ['480p', '768p']
  definition.capabilities.defaults.resolution = '768p'
  definition.second_prices = { '480p': 0.05, '768p': 0.07 }
  const editor = await renderVideoEditor(definition)
  const second = editor.control<HTMLInputElement>('Resolution 2')
  await enterValue(second, '480')
  assert.equal(second.getAttribute('aria-invalid'), 'true')
  assert.equal(validateSecondPricing(editor.value), false)
  await enterValue(second, '1080')
  assert.deepEqual(editor.value.second_prices, { '480p': 0.05, '1080p': 0.07 })
  assert.equal(validateSecondPricing(editor.value), true)
  assert.equal(editor.value.capabilities.defaults.resolution, '1080p')
})

test('adding the first resolution automatically selects it as the default', async () => {
  const definition = defaultVideoDefinition()
  definition.capabilities.resolutions = []
  definition.capabilities.defaults.resolution = ''
  const editor = await renderVideoEditor(definition)
  await act(async () => editor.button('Add resolution').click())
  await enterValue(editor.control<HTMLInputElement>('Resolution 1'), '768')
  assert.equal(editor.value.capabilities.defaults.resolution, '768p')
  assert.equal(
    editor.control<HTMLSelectElement>('Default resolution').value,
    '768p'
  )
})

test('existing named resolutions remain intact when their price is edited', async () => {
  const definition = defaultVideoDefinition()
  definition.capabilities.resolutions = ['2k', 'native4k']
  definition.capabilities.defaults.resolution = 'native4k'
  definition.second_prices = { '2k': 0.1, native4k: 0.2 }
  const editor = await renderVideoEditor(definition)
  assert.equal(editor.control<HTMLInputElement>('Resolution 1').value, '2k')
  await enterValue(editor.control<HTMLInputElement>('USD per second 2'), '0.3')
  assert.deepEqual(editor.value.capabilities.resolutions, ['2k', 'native4k'])
  assert.deepEqual(editor.value.second_prices, { '2k': 0.1, native4k: 0.3 })
  assert.equal(editor.value.capabilities.defaults.resolution, 'native4k')
})

test('new definitions enable all three reference types with zero to three items', async () => {
  const editor = await renderVideoEditor()
  assert.deepEqual(editor.value.capabilities.media, [
    { type: 'image', field: 'images', min_items: 0, max_items: 3 },
    { type: 'video', field: 'metadata.video_urls', min_items: 0, max_items: 3 },
    { type: 'audio', field: 'metadata.audio_urls', min_items: 0, max_items: 3 },
  ])
  for (const label of [
    'Reference images',
    'Reference videos',
    'Reference audio',
  ]) {
    assert.equal(
      editor.control<HTMLButtonElement>(label).getAttribute('aria-checked'),
      'true'
    )
  }
  assert.equal(editor.changes.length, 0)
})

test('opening an existing definition preserves disabled media and enabling a type uses zero to three', async () => {
  const definition = defaultVideoDefinition()
  definition.capabilities.media = [
    { type: 'image', field: 'images', min_items: 1, max_items: 9 },
  ]
  const editor = await renderVideoEditor(definition)
  assert.equal(
    editor
      .control<HTMLButtonElement>('Reference videos')
      .getAttribute('aria-checked'),
    'false'
  )
  assert.equal(editor.changes.length, 0)
  await act(async () =>
    editor.control<HTMLButtonElement>('Reference videos').click()
  )
  assert.deepEqual(editor.value.capabilities.media, [
    { type: 'image', field: 'images', min_items: 1, max_items: 9 },
    { type: 'video', field: 'metadata.video_urls', min_items: 0, max_items: 3 },
  ])
})

test('advanced settings start collapsed and opening them preserves stored capability values', async () => {
  const definition = defaultVideoDefinition()
  definition.protocol = 'legacy_video'
  definition.capabilities.supports_audio = true
  delete definition.capabilities.defaults.aspect_ratio
  definition.capabilities.advanced_fields = [
    { name: 'Seed', path: 'metadata.seed', widget: 'number', required: false },
  ]
  const editor = await renderVideoEditor(definition)
  const advanced = editor.button('Advanced video settings')
  assert.equal(advanced.getAttribute('aria-expanded'), 'false')
  assert.equal(
    editor.container.textContent?.includes('Allowed video seconds'),
    false
  )
  await act(async () => advanced.click())
  assert.equal(advanced.getAttribute('aria-expanded'), 'true')
  assert.equal(
    editor.control<HTMLSelectElement>('Video protocol').value,
    'legacy_video'
  )
  assert.equal(
    editor.control<HTMLInputElement>('Default aspect ratio').value,
    ''
  )
  assert.equal(editor.changes.length, 0)
  assert.deepEqual(editor.value, definition)
})

test('fixed duration options remain authoritative until explicitly cleared in advanced settings', async () => {
  const definition = defaultVideoDefinition()
  definition.capabilities.durations = { supported: true, values: [6, 10] }
  definition.capabilities.defaults.duration = 6
  const editor = await renderVideoEditor(definition)
  const minimum = editor.control<HTMLInputElement>('Minimum video seconds')
  const maximum = editor.control<HTMLInputElement>('Maximum video seconds')
  assert.equal(minimum.value, '6')
  assert.equal(maximum.value, '10')
  assert.equal(minimum.disabled, true)
  assert.equal(maximum.disabled, true)
  await act(async () => editor.button('Advanced video settings').click())
  assert.deepEqual(editor.value.capabilities.durations.values, [6, 10])
  const options = editor.control<HTMLInputElement>('Allowed video seconds')
  await enterValue(options, '')
  await act(async () =>
    options.dispatchEvent(
      new dom.FocusEvent('focusout', { bubbles: true }) as unknown as Event
    )
  )
  assert.deepEqual(editor.value.capabilities.durations, {
    supported: true,
    values: [],
    min: 6,
    max: 10,
  })
  assert.equal(minimum.disabled, false)
  assert.equal(maximum.disabled, false)
  assert.equal(editor.value.capabilities.defaults.duration, 6)
})

test('editing the minimum duration keeps the hidden default valid and preserves the step', async () => {
  const definition = defaultVideoDefinition()
  definition.capabilities.durations.step = 2
  const editor = await renderVideoEditor(definition)
  await enterValue(
    editor.control<HTMLInputElement>('Minimum video seconds'),
    '8'
  )
  assert.equal(editor.value.capabilities.defaults.duration, 8)
  assert.equal(editor.value.capabilities.durations.step, 2)
  assert.equal(editor.value.capabilities.durations.max, 15)
})
