import { expect, it } from 'vitest'
import en from '../../i18n/locales/en.json'
import fr from '../../i18n/locales/fr.json'

function keysOf(messages: object, prefix = ''): string[] {
  return Object.entries(messages).flatMap(([key, value]) =>
    typeof value === 'object' ? keysOf(value, `${prefix}${key}.`) : `${prefix}${key}`
  )
}

it('108-4 every text exists in English and in French', () => {
  expect(keysOf(fr).toSorted()).toEqual(keysOf(en).toSorted())
})
