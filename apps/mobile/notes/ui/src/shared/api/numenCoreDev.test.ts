/**
 * The stand-in for the native NumenCore plugin when the page runs in a desktop browser under `npm run dev`: the core
 * the dev command started, a screen lock that always passes, and the clipboard for shared text.
 */
import { describe, expect, it, vi } from 'vitest'
import { createDevNumenCore } from './numenCoreDev'

const DEV_CORE = {
  port: 41234,
  token: 't0ken',
  dir: '/home/dev/.cache/numen/mobile-dev',
  syncService: 'test.sync.service',
  accountService: 'test.account.service',
  computeService: 'test.compute.service',
  chatHistoryService: 'test.chat-history.service',
  termsUrl: 'https://example.com/terms',
  privacyUrl: 'https://example.com/privacy',
  computePrivacyUrl: 'https://example.com/compute/privacy',
  subscriptionsUrl: 'https://example.com/subscriptions',
  appVersion: 'dev',
}
const DEV_CORE_LINE = JSON.stringify(DEV_CORE)
const NOT_RUNNING = 'the dev core is not running: start the page with npm run dev'

function createCore(line: string | undefined) {
  const clipboard = { writeText: vi.fn<(text: string) => Promise<void>>(async () => undefined) }
  const core = createDevNumenCore(line, clipboard)
  return { core, clipboard }
}

describe('createDevNumenCore start', () => {
  it('returns the port, folder, token and sync service of the dev core', async () => {
    const { core } = createCore(DEV_CORE_LINE)

    await expect(core.start()).resolves.toStrictEqual(DEV_CORE)
  })

  it('rejects when the dev core is not running', async () => {
    const { core } = createCore(undefined)

    await expect(core.start()).rejects.toThrow(NOT_RUNNING)
  })

  it('rejects when the line of the dev core is not JSON', async () => {
    const { core } = createCore('port 41234')

    await expect(core.start()).rejects.toThrow(NOT_RUNNING)
  })

  it.each([
    ['the port is a text', { ...DEV_CORE, port: '41234' }],
    ['the folder is missing', { ...DEV_CORE, dir: undefined }],
    ['the token is not a text', { ...DEV_CORE, token: null }],
    [
      'the sync service is missing',
      { port: 41234, token: 't0ken', dir: '/home/dev/.cache/numen/mobile-dev' },
    ],
    ['the account service is missing', { ...DEV_CORE, accountService: undefined }],
    ['the compute service is missing', { ...DEV_CORE, computeService: undefined }],
    ['the chat history service is missing', { ...DEV_CORE, chatHistoryService: undefined }],
    ['the address of the terms is missing', { ...DEV_CORE, termsUrl: undefined }],
  ])('rejects when %s', async (_, line) => {
    const { core } = createCore(JSON.stringify(line))

    await expect(core.start()).rejects.toThrow(NOT_RUNNING)
  })
})

describe('createDevNumenCore screen lock', () => {
  it('passes the screen lock, which a desktop browser does not have', async () => {
    const { core } = createCore(DEV_CORE_LINE)

    await expect(core.checkScreenLock({ title: 'Recovery words', description: 'Unlock' })).resolves.toBeUndefined()
  })
})

describe('createDevNumenCore share and copy', () => {
  it('writes shared text to the clipboard', async () => {
    const { core, clipboard } = createCore(DEV_CORE_LINE)

    await core.shareText({ text: 'anemone birch clover' })

    expect(clipboard.writeText).toHaveBeenCalledWith('anemone birch clover')
  })

  it('writes an ordinary text to the clipboard', async () => {
    const { core, clipboard } = createCore(DEV_CORE_LINE)

    await core.copyText({ text: 'Peas go out in March.' })

    expect(clipboard.writeText).toHaveBeenCalledWith('Peas go out in March.')
  })

  it('writes sensitive text to the clipboard', async () => {
    const { core, clipboard } = createCore(DEV_CORE_LINE)

    await core.copySensitiveText({ text: 'anemone birch clover', label: 'Recovery words' })

    expect(clipboard.writeText).toHaveBeenCalledWith('anemone birch clover')
  })
})

describe('createDevNumenCore start of a line that is not JSON', () => {
  it('keeps why the line could not be read', async () => {
    const { core } = createCore('port 41234')

    const failure: unknown = await core.start().catch((error: unknown) => error)

    expect(failure).toBeInstanceOf(Error)
    expect((failure as Error).cause).toBeInstanceOf(SyntaxError)
  })
})

describe('createDevNumenCore microphone', () => {
  it('says that the development browser has no native microphone', async () => {
    const { core } = createCore(DEV_CORE_LINE)

    await expect(core.openAudio()).rejects.toThrow('The development browser has no native microphone.')
  })

  it('reports the microphone permission as undecided', async () => {
    const { core } = createCore(DEV_CORE_LINE)

    await expect(core.checkPermissions()).resolves.toEqual({ microphone: 'prompt' })
  })

  it('closes no audio, since none was opened', async () => {
    const { core } = createCore(DEV_CORE_LINE)

    await expect(core.closeAudio({ sourceId: 'microphone-1', shouldDiscard: true })).resolves.toBeUndefined()
  })
})
