import { describe, expect, it } from 'vitest'
import { usePresetTab } from './kind'
import { StopReason } from '../../lib/stop'
import { asFailure, asValue } from '@numen/plugin-sdk'
import {
  DEFAULTS,
  NO_BOUNDS,
  type Curve,
  type Goal,
  type Point,
  type Presets,
  type Preset,
  type Settings,
} from '../../lib/presets'
import type { PresetReadResult, PresetWriteResult } from '../../lib/presetResults'
import { BOUNDS } from '../fixtures'
import { ERRORS } from '../../lib/wire/errors'
import { createMockBufferHost } from '@numen/plugin-sdk/testing'
import { WORDS as words } from '../lib/words'
import PresetTab from '../ui/PresetTab.vue'
import type { ErrorCode, CardsFailure } from '../../types'
import type { PresetTabState } from './types'

const point = (overrides: Partial<Point> = {}): Point => ({
  reviews: 0,
  minutes: 0,
  retained: 0,
  due: 0,
  through: 0,
  canLearnEveryCard: true,
  closed: [],
  clears: 0,
  learned: 0,
  short: 0,
  backlog: [],
  ...overrides,
})

const curve: Curve = {
  goal: 'minutes',
  grid: [0, 10, 20, 30],
  days: [],
  at: [
    point(),
    point({ reviews: 40, retained: 0.8 }),
    point({ reviews: 80, retained: 0.88 }),
    point({ reviews: 120, retained: 0.93 }),
  ],
  now: { index: 2, value: 20, day: '' },
  suggested: { index: 3, value: 30, day: '' },
  decks: 1,
  cards: 400,
  overdue: 0,
  unbegun: 0,
  isHonest: true,
}

/** The review day used by every test, so a date goal counts from one fixed day. */
const NOW = '2026-08-30'

/** The same range read as days, which is the goal a date steers. */
const dated: Curve = {
  ...curve,
  goal: 'date',
  grid: [10, 20, 30, 40],
  days: ['2026-09-09', '2026-09-19', '2026-09-29', '2026-10-09'],
  at: curve.at.map((one) => ({ ...one, minutes: 45 })),
}

/** A vault answering with one preset and that curve, and what was written into it. */
/** The preset every test opens; its values match the marks on the curve. */
const STEADY: Settings = { ...DEFAULTS, minutesADay: 20, reviewsADay: 80, retention: 0.88 }

type ReadPreset = Extract<PresetReadResult, { ok: true }>['value']

/** The stubbed read result: parts of the preset, or an error in place of them. */
type ReadOver = Partial<ReadPreset> & { readonly error?: ErrorCode }

/** The stubbed write result: the resulting file, or an error in place of it. */
type WriteOver = { readonly error?: CardsFailure; readonly at?: string }

const readAs = (base: ReadPreset, overrides: ReadOver): PresetReadResult =>
  overrides.error ? asFailure(overrides.error) : asValue({ ...base, ...overrides })

const writeAs = (overrides: WriteOver, version: bigint): PresetWriteResult =>
  overrides.error ? asFailure(overrides.error) : asValue({ at: overrides.at ?? 'two', version })

const openPresetTab = async (
  settings: Partial<Settings> = {},
  answers: Curve | ((request: Settings) => Curve | Promise<Curve>) = curve,
  reading: (time: number) => ReadOver = () => ({}),
  writing: (time: number) => WriteOver | Promise<WriteOver> = () => ({}),
) => {
  const content: Settings[] = []
  const request: Goal[] = []
  const closed: string[] = []
  const messages: [string, string | undefined][] = []
  let times = 0
  let writes = 0
  let stored = 1n
  const core: Presets = {
    read: async (path) =>
      readAs(
        {
          preset: {
            path,
            title: 'Steady',
            settings: { ...STEADY, ...settings },
            problems: [],
            stops: StopReason.NOTHING,
            stopsOn: StopReason.NOTHING,
          },
          at: 'one',
          version: stored,
          bounds: BOUNDS,
        },
        reading(times++),
      ),
    getDeckPreset: async () => asValue({ preset: null, at: '', version: 0n, bounds: NO_BOUNDS }),
    list: async () => [],
    createPreset: async () => asValue({ path: '' }),
    scheduleDeck: async () => asValue({ at: '', version: 1n }),
    write: async (_path, payload) => {
      content.push(payload)
      stored += 1n
      return writeAs(await writing(writes++), stored)
    },
    getCurve: async (_path, params) => {
      request.push(params.goal)
      return typeof answers === 'function' ? answers(params) : answers
    },
  }
  const buffers = createMockBufferHost()
  const kind = usePresetTab({
    component: PresetTab,
    core,
    buffers,
    closeTab: (tab: string) => {
      closed.push(tab)
    },
    writeMessage: (text, severity) => {
      messages.push([text, severity])
    },
    getToday: () => NOW,
  })
  const state = kind.kind.open?.('Steady.md', 'preset:Steady.md')
  if (!state) throw new Error('review card missing')
  // The read and the curve behind it are two answers, and both are awaited.
  await Promise.resolve()
  await Promise.resolve()
  await Promise.resolve()
  return {
    state,
    writtenFiles: content,
    requests: request,
    closed,
    messages,
    buffers,
    core,
    kind,
    getState: kind.getState,
    applyPathChanges: kind.applyPathChanges,
    flush: kind.flush,
  }
}

const flushPromises = async () => {
  for (let i = 0; i < 10; i += 1) await Promise.resolve()
}

const opening = async (file: Partial<Settings>) => {
  let resolveRead: () => void = () => undefined
  const target = new Promise<void>((settle) => {
    resolveRead = settle
  })
  const content: Settings[] = []
  let stored = 1n
  const core: Presets = {
    read: async (path) => {
      await target
      return asValue({
        preset: {
          path,
          title: 'Steady',
          settings: { ...STEADY, ...file },
          problems: [],
          stops: StopReason.NOTHING,
          stopsOn: StopReason.NOTHING,
        },
        at: 'one',
        version: stored,
        bounds: BOUNDS,
      })
    },
    getDeckPreset: async () => asValue({ preset: null, at: '', version: 0n, bounds: NO_BOUNDS }),
    list: async () => [],
    createPreset: async () => asValue({ path: '' }),
    scheduleDeck: async () => asValue({ at: '', version: 1n }),
    write: async (_path, payload) => {
      content.push(payload)
      stored += 1n
      return asValue({ at: 'two', version: stored })
    },
    getCurve: async () => curve,
  }
  const kind = usePresetTab({
    component: PresetTab,
    core,
    buffers: createMockBufferHost(),
    closeTab: () => undefined,
    writeMessage: () => undefined,
    getToday: () => NOW,
  })
  return {
    tab: kind.kind.open?.('Steady.md', 'preset:Steady.md') as PresetTabState,
    written: content,
    resolveRead,
  }
}

const createPresetRead = (settings: Settings, title = 'Steady'): ReadOver => ({
  preset: {
    path: 'Steady.md',
    title,
    settings,
    problems: [],
    stops: StopReason.NOTHING,
    stopsOn: StopReason.NOTHING,
  },
})

const rejectedWrite = (): WriteOver => ({ error: 'changed' })

const neverWritten = () => new Promise<WriteOver>(() => undefined)

describe('the tab a preset is drawn in', () => {
  it('is the state of the open preset, requested for by its path', async () => {
    const { state, getState } = await openPresetTab()
    expect(getState('Steady.md')?.id).toBe('Steady.md')
    expect(getState('Steady.md')?.settings).toBe(state.settings)
  })

  it('is called by the title the file names, and found again by its path', async () => {
    const { state, kind } = await openPresetTab()
    expect(kind.kind.getTitle?.(state)).toBe('Steady')
    expect(kind.kind.getIdentity?.('Steady.md')).toBe('Steady.md')
    expect(kind.kind.getTarget?.(state)).toStrictEqual({ path: 'Steady.md', title: 'Steady' })
    expect(kind.kind.getOpenTab?.(state)).toStrictEqual({ path: 'Steady.md' })
  })

  it('is called by its file where no title is known, and by a word where no file is', async () => {
    const { kind } = await openPresetTab()
    expect(kind.getTitle('presets/Plan.md')).toBe('Plan.md')
    expect(kind.getTitle('')).toBe(words.newPreset)
  })

  it('keeps the title it was read under where a later read names none', async () => {
    const { state, kind } = await openPresetTab({}, curve, (time) =>
      time === 0 ? {} : createPresetRead(STEADY, ''),
    )
    state.actions.reload()
    await flushPromises()
    expect(kind.getTitle('Steady.md')).toBe('Steady')
  })
})

describe('a preset moved to another path', () => {
  it('takes its title and its tab to the new path, and leaves nothing at the old one', async () => {
    const { state, kind, getState, applyPathChanges } = await openPresetTab()
    applyPathChanges([], [{ from: 'Steady.md', to: 'Slow.md' }])
    expect(kind.getTitle('Slow.md')).toBe('Steady')
    expect(kind.getTitle('Steady.md')).toBe('Steady.md')
    expect(getState('Slow.md')?.settings).toBe(state.settings)
    expect(getState('Steady.md')).toBeUndefined()
  })

  it('moves nothing where no tab holds the path', async () => {
    const reads: number[] = []
    const { applyPathChanges } = await openPresetTab({}, curve, (time) => {
      reads.push(time)
      return {}
    })
    expect(() => applyPathChanges([], [{ from: 'Other.md', to: 'Else.md' }])).not.toThrow()
    applyPathChanges(['Other.md'])
    await flushPromises()
    expect(reads).toStrictEqual([0])
  })
})

describe('a tab before its first read lands', () => {
  it('holds no problems', async () => {
    const { tab } = await opening({})
    expect(tab.status.problems.value).toStrictEqual([])
  })
})

describe('a tab read again', () => {
  it('reads the file again when requested to', async () => {
    const { state } = await openPresetTab({}, curve, (time) =>
      time === 0 ? {} : createPresetRead({ ...STEADY, newADay: 7 }),
    )
    state.actions.reload()
    await flushPromises()
    expect(state.settings.value.newADay).toBe(7)
  })

  it('stops saying a read failed once a read succeeds', async () => {
    const { state } = await openPresetTab({}, curve, (time) =>
      time === 0 ? { error: 'notFound' } : {},
    )
    expect(state.status.errorMessage.value).not.toBe('')
    state.actions.reload()
    await flushPromises()
    expect(state.status.errorMessage.value).toBe('')
  })
})

// A choice that is not yet written is kept when a read completes; the read does
// not overwrite it.
describe('a choice not yet written, across a read', () => {
  it('keeps the goal chosen', async () => {
    const { state, applyPathChanges } = await openPresetTab({}, curve, () => ({}), rejectedWrite)
    state.actions.chooseGoal('retention')
    await flushPromises()
    applyPathChanges(['Steady.md'])
    await flushPromises()
    expect(state.settings.value.goal).toBe('retention')
  })

  it('keeps the day a date goal named where the file named none', async () => {
    const { state, applyPathChanges } = await openPresetTab(
      { byDate: '' },
      dated,
      () => ({}),
      rejectedWrite,
    )
    state.actions.chooseGoal('date')
    await flushPromises()
    applyPathChanges(['Steady.md'])
    await flushPromises()
    expect(state.settings.value.byDate).toBe('2026-09-29')
  })

  it('takes up the file’s day where the goal chosen kept the day it had', async () => {
    const { state, applyPathChanges } = await openPresetTab(
      { byDate: '2026-12-25' },
      dated,
      (time) => (time === 0 ? {} : createPresetRead({ ...STEADY, byDate: '2027-01-01' })),
      rejectedWrite,
    )
    state.actions.chooseGoal('date')
    await flushPromises()
    applyPathChanges(['Steady.md'])
    await flushPromises()
    expect(state.settings.value.goal).toBe('date')
    expect(state.settings.value.byDate).toBe('2027-01-01')
  })

  it('keeps where the knob was moved to', async () => {
    const { state, applyPathChanges } = await openPresetTab()
    state.actions.moveSlider(3)
    applyPathChanges(['Steady.md'])
    await flushPromises()
    expect(state.settings.value.minutesADay).toBe(30)
  })

  it('takes up the file’s value where what was typed changed nothing', async () => {
    const { state, applyPathChanges } = await openPresetTab({}, curve, (time) =>
      time === 0 ? {} : createPresetRead({ ...STEADY, counts: 'shows' }),
    )
    state.actions.updateSetting('counts', 'hours')
    applyPathChanges(['Steady.md'])
    await flushPromises()
    expect(state.settings.value.counts).toBe('shows')
  })
})

describe('the goal chosen again', () => {
  it('writes nothing where it is the goal already standing', async () => {
    const { state, writtenFiles } = await openPresetTab()
    state.actions.chooseGoal('minutes')
    await flushPromises()
    expect(writtenFiles).toStrictEqual([])
  })
})

describe('the knob, as a field is typed', () => {
  it('stays at its current position where the field is not the one the goal steers', async () => {
    const { state } = await openPresetTab()
    state.actions.updateSetting('newADay', 4)
    await flushPromises()
    expect(state.curves.place.value).toBe(2)
  })

  it('goes to the first place where the value typed is nearest it', async () => {
    const { state } = await openPresetTab()
    state.actions.updateSetting('minutesADay', 1)
    await flushPromises()
    expect(state.curves.place.value).toBe(0)
  })

  it('goes to the place nearest a value typed that the curve already answers', async () => {
    const { state, requests } = await openPresetTab(
      {},
      { ...curve, now: { index: 1, value: 20, day: '' } },
    )
    expect(state.curves.place.value).toBe(1)
    state.actions.updateSetting('minutesADay', 20)
    await flushPromises()
    expect(state.curves.place.value).toBe(2)
    expect(requests).toStrictEqual(['minutes'])
  })
})

describe('the preset of a note', () => {
  const deck = (preset: Preset | null, error?: ErrorCode) => async () =>
    error ? asFailure(error) : asValue({ preset, at: '', version: 0n, bounds: NO_BOUNDS })
  const note = (path: string, type: string) => ({
    path,
    title: '',
    type,
    isFolder: false,
    others: [],
    tab: '',
  })
  const SLOW: Preset = {
    path: 'presets/Slow.md',
    title: 'Slow',
    settings: STEADY,
    problems: [],
    stops: StopReason.NOTHING,
    stopsOn: StopReason.NOTHING,
  }

  it('is a preset itself, and a note too', async () => {
    const { kind } = await openPresetTab()

    expect(await kind.findPreset(note('Plan.md', 'preset'))).toStrictEqual({
      ok: true,
      at: 'Plan.md',
    })
    expect(await kind.findPreset(note('Plan.md', 'note'))).toStrictEqual({
      ok: true,
      at: 'Plan.md',
    })
  })

  it('of a deck is the preset it is scheduled by, called what that preset is called', async () => {
    const { kind, core } = await openPresetTab()
    core.getDeckPreset = deck(SLOW)

    expect(await kind.findPreset(note('Animals.md', 'deck'))).toStrictEqual({
      ok: true,
      at: 'presets/Slow.md',
    })
    expect(kind.getTitle('presets/Slow.md')).toBe('Slow')
  })

  it('of a deck naming no preset is none, and the defaults schedule it', async () => {
    const { kind, core } = await openPresetTab()
    core.getDeckPreset = deck({ ...SLOW, path: '', title: '' })

    expect(await kind.findPreset(note('Animals.md', 'deck'))).toStrictEqual({
      ok: false,
      text: words.noPreset,
      severity: 'warning',
    })
  })

  it('of a deck the vault would not read is none, with the reason', async () => {
    const { kind, core } = await openPresetTab()
    core.getDeckPreset = deck(null, 'notADeck')

    expect(await kind.findPreset(note('Animals.md', 'deck'))).toStrictEqual({
      ok: false,
      text: ERRORS.notADeck,
      severity: 'error',
    })
  })

  it('opens in a preset tab where there is one', async () => {
    const { kind, core, messages } = await openPresetTab()
    core.getDeckPreset = deck(SLOW)
    const openedTabs: [string, string][] = []

    await kind.openPresetOf(note('Animals.md', 'deck'), (one, path) => {
      openedTabs.push([one, path])
    })

    expect(openedTabs).toStrictEqual([['preset', 'presets/Slow.md']])
    expect(messages).toStrictEqual([])
  })

  it('writes why there is none and opens nothing', async () => {
    const { kind, core, messages } = await openPresetTab()
    core.getDeckPreset = deck({ ...SLOW, path: '', title: '' })
    const openedTabs: [string, string][] = []

    await kind.openPresetOf(note('Animals.md', 'deck'), (one, path) => {
      openedTabs.push([one, path])
    })

    expect(openedTabs).toStrictEqual([])
    expect(messages).toStrictEqual([[words.noPreset, 'warning']])
  })
})

describe('a preset made', () => {
  it('is requested of the vault under the name and the folder it was given', async () => {
    const { kind, core } = await openPresetTab()
    core.createPreset = async (title, folder) => asValue({ path: `${folder}/${title}.md` })

    expect(await kind.kind.createFile?.('plans', 'Slow')).toStrictEqual(
      asValue({ path: 'plans/Slow.md' }),
    )
  })
})

describe('the presets written out when the window quits', () => {
  it('are the ones the tabs hold unwritten, written by the buffers of the window', async () => {
    const { state, writtenFiles, buffers } = await openPresetTab()
    state.actions.updateSetting('newADay', 4)

    await buffers.flush()

    expect(writtenFiles.at(-1)?.newADay).toBe(4)
  })
})

describe('what the window asks of a preset tab', () => {
  it('is to write its unsaved changes out, and answer once they are', async () => {
    const { state, writtenFiles, kind } = await openPresetTab()
    state.actions.updateSetting('newADay', 4)

    await kind.kind.flushPending?.(state)

    expect(writtenFiles.at(-1)?.newADay).toBe(4)
  })

  it('is to write the unsaved preset changes wherever its file went since the tab opened', async () => {
    const { state, writtenFiles, kind } = await openPresetTab()
    state.actions.updateSetting('newADay', 4)
    kind.applyPathChanges(['Beside.md'], [{ from: 'Steady.md', to: 'Beside.md' }])

    await kind.kind.flushPending?.(state)

    expect(writtenFiles.at(-1)?.newADay).toBe(4)
  })

  it('is to write nothing for a tab it does not hold', async () => {
    const { writtenFiles, kind } = await openPresetTab()

    await kind.kind.flushPending?.({ id: 'Elsewhere.md' } as never)

    expect(writtenFiles).toStrictEqual([])
  })
})

describe('the tab closed by the window', () => {
  it('is left to the preset, which writes its unsaved changes and then closes it', async () => {
    const { state, kind, closed } = await openPresetTab()
    expect(kind.kind.onClose?.(state, 'Steady.md')).toBe(false)
    await flushPromises()
    expect(closed).toStrictEqual(['Steady.md'])
  })
})

describe('a vault that does not answer', () => {
  it('leaves the tab saying so, and not saying it is reading', async () => {
    const { state } = await openPresetTab({}, curve, () => {
      throw new Error('the vault is gone')
    })
    expect(state.status.errorMessage.value).toBe(words.unreachable)
    expect(state.curves.isWaiting.value).toBe(false)
  })

  it('says so where the curve of a goal chosen is not answered', async () => {
    const { state } = await openPresetTab(
      {},
      (request) => (request.goal === 'retention' ? Promise.reject(new Error('gone')) : curve),
      () => ({}),
      neverWritten,
    )
    state.actions.chooseGoal('retention')
    await flushPromises()
    expect(state.status.errorMessage.value).toBe(words.noCurve)
  })

  it('says so where the curve of a setting typed is not answered', async () => {
    const { state } = await openPresetTab({}, (request) =>
      request.newADay === 4 ? Promise.reject(new Error('gone')) : curve,
    )
    state.actions.updateSetting('newADay', 4)
    await flushPromises()
    expect(state.status.errorMessage.value).toBe(words.noCurve)
  })
})
