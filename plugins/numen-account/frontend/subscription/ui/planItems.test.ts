import { setLanguage } from '@numen/ui'
import { afterEach, describe, expect, it } from 'vitest'
import { getLegalItems } from './planItems'

const DOCUMENTS = [
  { id: 'terms', title: 'Terms', url: 'https://numen.md/sync/terms' },
  { id: 'privacy', title: 'Privacy', url: 'https://numen.md/sync/privacy' },
  { id: 'refunds', title: 'Refunds', url: 'https://numen.md/sync/refunds' },
  { id: 'support', title: 'Support', url: 'https://numen.md/sync/support' },
]

const getTexts = () => getLegalItems(DOCUMENTS).map((one) => one.text)

afterEach(() => {
  setLanguage('en')
})

describe('the legal documents in the menu of the card', () => {
  it('are named in the language of the window', () => {
    expect(getTexts()).toStrictEqual(['Terms', 'Privacy', 'Refunds', 'Support'])

    setLanguage('ru')

    expect(getTexts()).toStrictEqual([
      'Условия использования',
      'Политика конфиденциальности',
      'Возврат средств',
      'Поддержка',
    ])
  })
})
