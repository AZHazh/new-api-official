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
import { useEffect } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { JsonCodeEditor } from '@/components/json-code-editor'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const example = JSON.stringify(
  { '*': 0.02, 'minimax-h3-ow-r2v-fast@1080P': 0.03 },
  null,
  2
)

export function MiniMaxPricingCard({ defaultValue }: { defaultValue: string }) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const form = useForm({ defaultValues: { rules: defaultValue || '{}' } })

  useEffect(() => {
    form.reset({ rules: defaultValue || '{}' })
  }, [defaultValue, form])

  const save = form.handleSubmit(async ({ rules }) => {
    try {
      const parsed: unknown = JSON.parse(rules)
      if (
        !parsed ||
        typeof parsed !== 'object' ||
        Array.isArray(parsed) ||
        Object.entries(parsed).some(
          ([key, value]) =>
            !key.trim() ||
            key !== key.trim() ||
            typeof value !== 'number' ||
            !Number.isFinite(value) ||
            value < 0
        )
      ) {
        throw new Error('invalid')
      }
    } catch {
      form.setError('rules', {
        message: t('Enter a JSON object with non-negative prices.'),
      })
      return
    }
    const result = await updateOption.mutateAsync({
      key: 'minimax_pricing.extra_per_second_cny',
      value: rules,
    })
    if (result.success) form.reset({ rules })
  })

  return (
    <SettingsSection title={t('MiniMax video pricing')}>
      <Form {...form}>
        <SettingsForm onSubmit={save}>
          <SettingsPageFormActions
            onSave={save}
            isSaving={updateOption.isPending}
          />
          <p className='text-muted-foreground text-sm'>
            {t(
              'Charge = (upstream cost + seconds × surcharge) × group ratio. Failed tasks are fully refunded. Existing tasks keep their original pricing.'
            )}
          </p>
          <FormField
            control={form.control}
            name='rules'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Surcharge per second (CNY)')}</FormLabel>
                <FormControl>
                  <JsonCodeEditor
                    value={field.value}
                    onChange={field.onChange}
                    name={field.name}
                    onBlur={field.onBlur}
                    textareaRef={field.ref}
                    ariaLabel={t('Surcharge per second (CNY)')}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Use * for all MiniMax models, a public model name for one model, or model@resolution for one resolution. More specific entries override general entries. An empty object adds no surcharge.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <pre className='bg-muted overflow-x-auto rounded-md p-3 text-xs'>
            {example}
          </pre>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
