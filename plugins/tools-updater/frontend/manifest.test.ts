/**
 * The settings the manifest declares for the release feed: the address is asked for under the
 * Custom channel alone. The command that checks now.
 */
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

interface Setting {
  readonly key: string
  readonly default?: unknown
  readonly options?: readonly { readonly value: string }[]
  readonly when?: { readonly setting: string; readonly is: readonly string[] }
}

interface Command {
  readonly id: string
  readonly title: string
}

const { settings, contributes } = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../manifest.json'), 'utf8'),
) as { settings: readonly Setting[]; contributes: { commands?: readonly Command[] } }

const findSetting = (key: string): Setting => {
  const found = settings.find((one) => one.key === key)
  if (!found) throw new Error(`the manifest declares no setting ${key}`)
  return found
}

describe('the release feed address setting', () => {
  it('is shown under the Custom channel and under no other', () => {
    const channel = findSetting('channel')
    const { when } = findSetting('endpoint')

    expect(channel.options?.map((one) => one.value)).toStrictEqual(['stable', 'nightly', 'custom'])
    expect(when).toStrictEqual({ setting: 'channel', is: ['custom'] })
  })

  it('is empty until one is typed', () => {
    expect(findSetting('endpoint').default).toBe('')
  })
})

describe('the command to check for updates', () => {
  it('is declared under the id the frontend registers', () => {
    expect(contributes.commands?.map(({ id, title }) => ({ id, title }))).toStrictEqual([
      { id: 'updates.check', title: 'Check for updates' },
    ])
  })
})
