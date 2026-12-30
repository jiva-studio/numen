import { afterEach, describe, expect, it, vi } from 'vitest'
import { createRetentionClient } from '../testing/retentionClient'
import { useRetention } from './useRetention'

describe('useRetention', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('reads the period from the chat history service by default', async () => {
    const fetch = vi.fn(() => Promise.resolve(Response.json({ unit: 'months', count: 6 })))
    vi.stubGlobal('fetch', fetch)
    const retention = useRetention()

    await retention.load()
    expect(fetch).toHaveBeenCalledExactlyOnceWith(
      expect.stringMatching(/\/md\.numen\.agents\.chat\.history\/GetRetention$/),
      expect.objectContaining({ method: 'POST' }),
    )
    expect(retention.choice.value).toBe('6 months')
  })

  it('has no choice before loading and skips unknown and current periods', async () => {
    const client = createRetentionClient()
    const preview = vi.spyOn(client, 'previewRetention')
    const retention = useRetention(client)
    expect(retention.choice.value).toBe('')

    await retention.load()
    expect(retention.choice.value).toBe('0 forever')
    await retention.choose('unknown')
    await retention.choose('0 forever')
    expect(preview).not.toHaveBeenCalled()
    expect(retention.choice.value).toBe('0 forever')
  })

  it('counts chats once while a choice is being checked', async () => {
    const client = createRetentionClient()
    const preview = vi.spyOn(client, 'previewRetention')
    const retention = useRetention(client)
    await retention.load()

    const first = retention.choose('1 months')
    const second = retention.choose('6 months')
    await Promise.all([first, second])
    expect(preview).toHaveBeenCalledExactlyOnceWith({ unit: 'months', count: 1 })
    expect(retention.preview.value?.affectedCount).toBe(3)
  })

  it('saves a confirmed period only once', async () => {
    const client = createRetentionClient()
    const confirm = vi.spyOn(client, 'confirmRetention')
    const retention = useRetention(client)
    await retention.load()
    await retention.choose('1 months')
    await retention.apply()
    await retention.apply()
    expect(confirm).toHaveBeenCalledExactlyOnceWith('preview')
    expect(retention.choice.value).toBe('1 months')
  })
})
