/** A preset tab open over a fake vault that answers with one curve and records the writes. */
import { asFailure, asValue } from '@numen/plugin-sdk'
import { createMockBufferHost } from '@numen/plugin-sdk/testing'
import {
  DEFAULTS,
  NO_BOUNDS,
  type Curve,
  type Goal,
  type Presets,
  type Settings,
} from '../../lib/presets'
import type { PresetReadResult, PresetWriteResult } from '../../lib/presetResults'
import { StopReason } from '../../lib/stop'
import type { CardsFailure, ErrorCode } from '../../types'
import { usePresetTab } from '../model/kind'
import type { PresetTabState } from '../model/types'
import PresetTab from '../ui/PresetTab.vue'
import { BOUNDS } from './index'
import { buildPoint } from './point'

export const curve: Curve = {
  goal: 'minutes',
  grid: [0, 10, 20, 30],
  days: [],
  at: [
    buildPoint(),
    buildPoint({ reviews: 40, retained: 0.8 }),
    buildPoint({ reviews: 80, retained: 0.88 }),
    buildPoint({ reviews: 120, retained: 0.93 }),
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
export const NOW = '2026-08-30'

/** The same range read as days, which is the goal a date steers. */
export const dated: Curve = {
  ...curve,
  goal: 'date',
  grid: [10, 20, 30, 40],
  days: ['2026-09-09', '2026-09-19', '2026-09-29', '2026-10-09'],
  at: curve.at.map((one) => ({ ...one, minutes: 45 })),
}

/** The preset every test opens; its values match the marks on the curve. */
export const STEADY: Settings = { ...DEFAULTS, minutesADay: 20, reviewsADay: 80, retention: 0.88 }

type ReadPreset = Extract<PresetReadResult, { ok: true }>['value']

/** The stubbed read result: parts of the preset, or an error in place of them. */
export type PresetReadReply = Partial<ReadPreset> & { readonly error?: ErrorCode }

/** The stubbed write result: the resulting file, or an error in place of it. */
export type PresetWriteReply = { readonly error?: CardsFailure; readonly at?: string }

const readAs = (base: ReadPreset, overrides: PresetReadReply): PresetReadResult =>
  overrides.error ? asFailure(overrides.error) : asValue({ ...base, ...overrides })

const writeAs = (overrides: PresetWriteReply, version: bigint): PresetWriteResult =>
  overrides.error ? asFailure(overrides.error) : asValue({ at: overrides.at ?? 'two', version })

export const openPresetTab = async (
  settings: Partial<Settings> = {},
  answers: Curve | ((request: Settings) => Curve | Promise<Curve>) = curve,
  reading: (time: number) => PresetReadReply = () => ({}),
  writing: (time: number) => PresetWriteReply | Promise<PresetWriteReply> = () => ({}),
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

/** A tab whose first read waits until the test answers it. */
export const openWaitingPresetTab = (file: Partial<Settings>) => {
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

export const flushPromises = async () => {
  for (let i = 0; i < 10; i += 1) await Promise.resolve()
}
