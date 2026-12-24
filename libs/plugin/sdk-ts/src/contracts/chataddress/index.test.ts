import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { parse } from './index'

const fixtures = new URL(
  '../../../../sdk-go/contracts/chataddress/testdata/addresses.json',
  import.meta.url,
)
const cases: readonly { href: string; kind: string; chatId?: string; messageId?: string }[] =
  JSON.parse(readFileSync(fixtures, 'utf8'))

describe('chat addresses', () => {
  it.each(cases)('classifies $href as $kind', ({ href, ...target }) => {
    expect(parse(href)).toStrictEqual(target)
  })
})
