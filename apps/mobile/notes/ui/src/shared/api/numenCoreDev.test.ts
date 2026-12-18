/**
 * The stand-in for the native NumenCore plugin when the page runs in a desktop browser under `npm run dev`: the core
 * the dev command started, and recovery words held in memory.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createDevNumenCore } from './numenCoreDev'

const DEV_CORE = {
  port: 41234,
  token: 't0ken',
  dir: '/home/dev/.cache/numen/mobile-dev',
  syncService: 'test.sync.service',
}
const WORDS = [
  'anemone',
  'birch',
  'clover',
  'daisy',
  'elm',
  'fern',
  'gorse',
  'heather',
  'iris',
  'juniper',
  'kale',
  'lily',
]
const DEV_CORE_LINE = JSON.stringify(DEV_CORE)
const NOT_RUNNING = 'the dev core is not running: start the page with npm run dev'
const NO_WORDS = 'the phone keeps no recovery words'

const storage: NonNullable<Parameters<typeof createDevNumenCore>[1]> = new Map()

beforeEach(() => storage.clear())

function createCore(line: string | undefined) {
  const clipboard = { writeText: vi.fn<(text: string) => Promise<void>>(async () => undefined) }
  const core = createDevNumenCore(line, storage, clipboard)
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
    ['the folder is missing', { port: 41234, token: 't0ken', syncService: 'test.sync.service' }],
    ['the token is not a text', { ...DEV_CORE, token: null }],
    [
      'the sync service is missing',
      { port: 41234, token: 't0ken', dir: '/home/dev/.cache/numen/mobile-dev' },
    ],
  ])('rejects when %s', async (_, line) => {
    const { core } = createCore(JSON.stringify(line))

    await expect(core.start()).rejects.toThrow(NOT_RUNNING)
  })
})

describe('createDevNumenCore recovery words', () => {
  it('keeps the words, marks them saved and reads them back', async () => {
    const { core } = createCore(DEV_CORE_LINE)
    await core.start()

    await core.saveRecoveryWords({ words: WORDS, isSaved: false })
    expect(await core.getRecoveryWordsState()).toStrictEqual({ isKept: true, isSaved: false })

    await core.markRecoveryWordsSaved()
    expect(await core.getRecoveryWordsState()).toStrictEqual({ isKept: true, isSaved: true })
    expect(await core.readRecoveryWords()).toStrictEqual({ words: WORDS })
  })

  it('marks nothing saved while no words are kept', async () => {
    const { core } = createCore(DEV_CORE_LINE)

    await core.markRecoveryWordsSaved()

    expect(await core.getRecoveryWordsState()).toStrictEqual({ isKept: false, isSaved: false })
  })

  it('rejects reading words that were never kept', async () => {
    const { core } = createCore(DEV_CORE_LINE)
    await core.start()

    expect(await core.getRecoveryWordsState()).toStrictEqual({ isKept: false, isSaved: false })
    await expect(core.readRecoveryWords()).rejects.toThrow(NO_WORDS)
  })

  it('keeps the words of each dev folder apart', async () => {
    const { core } = createCore(DEV_CORE_LINE)
    await core.start()
    await core.saveRecoveryWords({ words: WORDS, isSaved: true })

    const { core: other } = createCore(JSON.stringify({ ...DEV_CORE, dir: '/tmp/numen-dev-other' }))
    await other.start()

    expect(await other.getRecoveryWordsState()).toStrictEqual({ isKept: false, isSaved: false })
    await expect(other.readRecoveryWords()).rejects.toThrow(NO_WORDS)
  })

  it('keeps the words for the next page over the same dev folder', async () => {
    const { core } = createCore(DEV_CORE_LINE)
    await core.start()
    await core.saveRecoveryWords({ words: WORDS, isSaved: false })

    const { core: reloaded } = createCore(DEV_CORE_LINE)
    await reloaded.start()

    expect(await reloaded.readRecoveryWords()).toStrictEqual({ words: WORDS })
  })
})

describe('createDevNumenCore share and copy', () => {
  it('writes shared text to the clipboard', async () => {
    const { core, clipboard } = createCore(DEV_CORE_LINE)

    await core.shareText({ text: 'anemone birch clover' })

    expect(clipboard.writeText).toHaveBeenCalledWith('anemone birch clover')
  })

  it('writes sensitive text to the clipboard', async () => {
    const { core, clipboard } = createCore(DEV_CORE_LINE)

    await core.copySensitiveText({ text: 'anemone birch clover' })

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
