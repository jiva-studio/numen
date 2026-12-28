/**
 * One recording as its tab reads it.
 */
import { describe, expect, it, vi } from 'vitest'
import type { Ref } from 'vue'
import { formatErrorMessage } from '@numen/plugin-sdk'
import { useTranscript } from './transcript'
import { CUES, TALK_URL, createPlayer, createRecordings, flush } from '../testing/fakes'
import type { Cue } from '../types'
import { t } from '../lib/t'

const open = (setup = createRecordings(), idleMs = 1) => {
  const { player, seeks } = createPlayer()
  const tab = useTranscript(setup.recordings, 'talks/Ants.mp3', {
    audioPlayer: player,
    plays: () => true,
    idleMs,
  })
  return { tab, player, seeks, ...setup }
}

describe('a recording firstRead', () => {
  it('is played from the address the application serves it at, and loaded into an empty player', async () => {
    const { tab, player } = open()
    await tab.content.firstRead
    expect(tab.playback.source.url.value).toBe(TALK_URL)
    expect(player.state.url.value).toBe(TALK_URL)
  })

  it('says it is loading until the answer lands, and no longer', async () => {
    const { tab } = open()
    expect(tab.content.isLoading.value).toBe(true)
    await tab.content.firstRead
    expect(tab.content.isLoading.value).toBe(false)
  })

  it('shows its words one cue to a line', async () => {
    const { tab } = open()
    await tab.content.firstRead
    expect(tab.draft.prose.value).toBe('The first thing said.\nThe second thing said.')
    expect(tab.lines.times.value).toStrictEqual(['0:00', '1:23'])
  })

  it('says what went wrong where the transcript could not be read', async () => {
    const setup = createRecordings()
    setup.state.readError = new Error('the plugin is not there')
    const { tab } = open(setup)
    await tab.content.firstRead
    expect(tab.content.error.value).toBe(formatErrorMessage(new Error('the plugin is not there')))
    expect(tab.content.isLoading.value).toBe(false)
  })
})

describe('a live text without times', () => {
  it('shows as prose without times, is not edited, and offers no Transcribe', async () => {
    const setup = createRecordings([], true)
    setup.state.article = 'A tidal mill stored seawater.\nIt turned at the ebb.'
    const { tab } = open(setup)
    await tab.content.firstRead

    expect(tab.draft.prose.value).toBe('A tidal mill stored seawater.\nIt turned at the ebb.')
    expect(tab.lines.timed.value).toBe(false)
    expect(tab.content.isEditable.value).toBe(false)
    expect(tab.options.isStartable.value).toBe(false)
  })
})

describe('creating the text of a recording', () => {
  it('is offered where nothing was heard and a plugin creates the text of the file', async () => {
    const { tab } = open(createRecordings([], true))
    await tab.content.firstRead
    expect(tab.options.isStartable.value).toBe(true)
    expect(tab.content.note.value).toBe(t('media.noTranscript'))
  })

  it('is not offered where no plugin creates the text of the file', async () => {
    const { tab } = open(createRecordings([], false))
    await tab.content.firstRead
    expect(tab.options.isStartable.value).toBe(false)
  })

  it('is not offered where there are words', async () => {
    const { tab } = open(createRecordings(CUES, true))
    await tab.content.firstRead
    expect(tab.options.isStartable.value).toBe(false)
  })

  it('runs the command that creates the text, and reads the words again after it', async () => {
    const setup = createRecordings([], true)
    const { tab, state } = open(setup)
    await tab.content.firstRead
    state.cues = CUES

    await tab.options.start()

    expect(state.textRuns).toBe(1)
    expect(tab.content.cues.value).toStrictEqual(CUES)
  })

  it('shows the error of a run that failed in the tab', async () => {
    const { tab, state } = open(createRecordings([], true))
    await tab.content.firstRead
    state.textError = new Error('the recording has no audio')

    await tab.options.start()

    expect(tab.content.error.value).toBe(formatErrorMessage(state.textError))
  })
})

describe('a transcript still growing', () => {
  it('is read again while work on it goes, once more when it ends, and is not edited meanwhile', async () => {
    const { tab, state } = open(createRecordings([], true))
    await tab.content.firstRead
    const before = state.reads

    state.cues = [CUES[0]!]
    state.onWork?.(true)
    await flush()
    expect(tab.content.note.value).toBe('')
    expect(tab.content.isEditable.value).toBe(false)
    state.cues = CUES
    state.onWork?.(false)
    await flush()

    expect(state.reads).toBe(before + 2)
    expect(tab.content.cues.value).toStrictEqual(CUES)
    expect(tab.content.isEditable.value).toBe(true)
  })

  it('says a run is going where there are no words yet', async () => {
    const { tab, state } = open(createRecordings([], true))
    await tab.content.firstRead
    state.onWork?.(true)
    await flush()
    expect(tab.content.note.value).toBe(t('media.transcribing'))
  })

  it('is left alone where work ended that never began', async () => {
    const { tab, state } = open()
    await tab.content.firstRead
    const before = state.reads
    state.onWork?.(false)
    await flush()
    expect(state.reads).toBe(before)
  })
})

describe('the words as a person edits them', () => {
  it('are written as cues once the typing has been still', async () => {
    vi.useFakeTimers()
    try {
      const { tab, state } = open()
      await tab.content.firstRead
      tab.draft.setProse('The first thing said.\nThe second thing, put right.')
      await vi.advanceTimersByTimeAsync(10)
      expect(state.writes).toStrictEqual([
        [CUES[0], { text: 'The second thing, put right.', from: 83_000, to: 85_000 }],
      ])
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('a recording firstRead at a place in its words', () => {
  it('seeks to the cue of the first span', async () => {
    const setup = createRecordings()
    setup.state.cueTimes.set(22, 83_000)
    const { tab, seeks } = open(setup)
    await tab.navigation.seekToSpans({ start: 22, end: 30 })
    expect(seeks.at(-1)).toStrictEqual([TALK_URL, 83_000])
  })

  it('keeps the position when no cue holds the span', async () => {
    const { tab, seeks } = open()
    await tab.navigation.seekToSpans({ start: 900, end: 910 })
    expect(seeks).toStrictEqual([])
  })

  it('seeks to the latest request when the earlier one resolves last', async () => {
    const setup = createRecordings()
    const resolvers = new Map<number, (ms: number) => void>()
    setup.recordings.findCueTime = (_, span) =>
      new Promise((resolve) => resolvers.set(span.start, resolve))
    const { tab, seeks } = open(setup)
    await tab.content.firstRead

    const earlier = tab.navigation.seekToSpans({ start: 22, end: 30 })
    const later = tab.navigation.seekToSpans({ start: 140, end: 150 })
    await flush()
    resolvers.get(140)?.(302_000)
    expect(await later).toBe(302_000)
    resolvers.get(22)?.(83_000)

    expect(await earlier).toBeNull()
    expect(seeks.at(-1)).toStrictEqual([TALK_URL, 302_000])
  })
})

describe('a recording whose file the vault changes', () => {
  it('reads its words again, and shows none once the transcript is deleted', async () => {
    const { tab, state } = open()
    await tab.content.firstRead
    state.cues = []

    state.onChange?.()
    await flush()

    expect(tab.content.cues.value).toStrictEqual([])
    expect(tab.lines.hasText.value).toBe(false)
  })
})

describe('a recording tab that closes', () => {
  it('stops listening for work and holds no words', async () => {
    const { tab, state } = open()
    await tab.content.firstRead
    tab.lifecycle.close()
    expect(state.isWatched).toBe(false)
    expect(tab.content.cues.value).toStrictEqual([])
  })

  it('writes the edit typed during a write once that write answers', async () => {
    vi.useFakeTimers()
    try {
      const setup = createRecordings()
      const answers: (() => void)[] = []
      setup.recordings.writeTranscript = (_, next) => {
        setup.state.writes.push(next)
        return answers.length === 0
          ? new Promise<void>((resolve) => {
              answers.push(resolve)
            })
          : Promise.resolve()
      }
      const { tab, state } = open(setup)
      await tab.content.firstRead

      tab.draft.setProse('The first thing said.\nThe second thing, put right.')
      await vi.advanceTimersByTimeAsync(10)
      tab.draft.setProse('The first thing, put right.\nThe second thing, put right.')
      tab.lifecycle.close()
      answers[0]!()
      await vi.advanceTimersByTimeAsync(20)

      expect(state.writes.map((next) => next.map((cue) => cue.text))).toStrictEqual([
        ['The first thing said.', 'The second thing, put right.'],
        ['The first thing, put right.', 'The second thing, put right.'],
      ])
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('a line chosen by its time', () => {
  it('seeks the player to the time of the line', async () => {
    const { tab, seeks } = open()
    await tab.content.firstRead

    tab.navigation.goToLine(1)

    expect(seeks.at(-1)).toStrictEqual([TALK_URL, 83_000])
  })

  it('seeks to the beginning for the first line', async () => {
    const { tab, seeks } = open()
    await tab.content.firstRead

    tab.navigation.goToLine(0)

    expect(seeks.at(-1)).toStrictEqual([TALK_URL, 0])
  })

  it('seeks nowhere for a line the transcript does not have', async () => {
    const { tab, seeks } = open()
    await tab.content.firstRead

    tab.navigation.goToLine(5)

    expect(seeks).toStrictEqual([])
  })
})

describe('initial state and article detection', () => {
  it('starts with empty cues, pageUrl, error, non-article, non-startable, and following enabled', async () => {
    const setup = createRecordings([], true)
    let rejectRead!: (err: Error) => void
    setup.recordings.readTranscript = () =>
      new Promise<readonly Cue[]>((_, reject) => {
        rejectRead = reject
      })
    const { tab } = open(setup)

    expect(tab.content.cues.value).toStrictEqual([])
    expect(tab.content.isArticle.value).toBe(false)
    expect(tab.content.pageUrl.value).toBe('')
    expect(tab.content.error.value).toBe('')
    expect(tab.content.following.value).toBe(true)

    rejectRead(new Error('failed'))
    await tab.content.firstRead
    expect(tab.options.isStartable.value).toBe(false)
  })

  it('does not treat a recording with timed cues as an article even when article text exists', async () => {
    const setup = createRecordings(CUES, false)
    setup.state.article = 'Fallback prose.'
    const { tab } = open(setup)
    await tab.content.firstRead

    expect(tab.content.isArticle.value).toBe(false)
    expect(tab.draft.prose.value).toBe('The first thing said.\nThe second thing said.')
  })

  it('is not startable while transcription work is active', async () => {
    const { tab, state } = open(createRecordings([], true))
    await tab.content.firstRead
    expect(tab.options.isStartable.value).toBe(true)

    state.onWork?.(true)
    await flush()

    expect(tab.options.isStartable.value).toBe(false)
  })
})

describe('overlapping reads and closed tabs', () => {
  it('ignores stale read results, stale errors, and stale loading completion', async () => {
    const setup = createRecordings()
    const pending: {
      resolve: (cues: readonly Cue[]) => void
      reject: (err: Error) => void
    }[] = []
    setup.recordings.readTranscript = () =>
      new Promise<readonly Cue[]>((resolve, reject) => {
        pending.push({ resolve, reject })
      })

    const { tab } = open(setup)
    tab.content.reload()
    expect(pending).toHaveLength(2)

    pending[0]!.resolve([CUES[0]!])
    await flush()
    expect(tab.content.isLoading.value).toBe(true)
    expect(tab.content.cues.value).toStrictEqual([])

    pending[1]!.resolve(CUES)
    await flush()
    expect(tab.content.isLoading.value).toBe(false)
    expect(tab.content.cues.value).toStrictEqual(CUES)

    tab.content.reload()
    tab.content.reload()
    expect(pending).toHaveLength(4)
    pending[3]!.resolve(CUES)
    await flush()
    pending[2]!.reject(new Error('stale failure'))
    await flush()
    expect(tab.content.error.value).toBe('')
  })

  it('ignores in-flight read completion and errors after close', async () => {
    const setup = createRecordings()
    let resolveRead!: (cues: readonly Cue[]) => void
    setup.recordings.readTranscript = () =>
      new Promise<readonly Cue[]>((resolve) => {
        resolveRead = resolve
      })

    const { tab } = open(setup)
    tab.lifecycle.close()
    resolveRead(CUES)
    await tab.content.firstRead

    expect(tab.content.cues.value).toStrictEqual([])
    expect(tab.content.isLoading.value).toBe(true)

    const errorSetup = createRecordings()
    let rejectRead!: (err: Error) => void
    errorSetup.recordings.readTranscript = () =>
      new Promise<readonly Cue[]>((_, reject) => {
        rejectRead = reject
      })
    const closed = open(errorSetup)
    closed.tab.lifecycle.close()
    rejectRead(new Error('late error'))
    await closed.tab.content.firstRead
    expect(closed.tab.content.error.value).toBe('')
  })
})

describe('createText, seekToSpans, reload, following, and close lifecycle', () => {
  it('ignores createText after close, drops pending edits on start, and suppresses errors after close', async () => {
    const closed = open(createRecordings([], true))
    await closed.tab.content.firstRead
    closed.tab.lifecycle.close()
    await closed.tab.options.start()
    expect(closed.state.textRuns).toBe(0)

    vi.useFakeTimers()
    try {
      const setup = createRecordings(CUES, true)
      const { tab, state } = open(setup, 50)
      await tab.content.firstRead
      tab.draft.setProse('Unsaved edit.\nSecond line.')
      state.cues = [{ text: 'Fresh cue.', from: 0, to: 1_000 }]

      await tab.options.start()
      await vi.advanceTimersByTimeAsync(60)

      expect(state.writes).toStrictEqual([])
      expect(tab.draft.prose.value).toBe('Fresh cue.')
    } finally {
      vi.useRealTimers()
    }

    const failing = createRecordings([], true)
    let rejectCreate!: (err: Error) => void
    failing.recordings.createText = () =>
      new Promise<void>((_, reject) => {
        rejectCreate = reject
      })
    const failingTab = open(failing)
    await failingTab.tab.content.firstRead
    const run = failingTab.tab.options.start()
    failingTab.tab.lifecycle.close()
    rejectCreate(new Error('late create failure'))
    await run
    expect(failingTab.tab.content.error.value).toBe('')
  })

  it('handles empty spans, closed tab, and lookup errors in seekToSpans', async () => {
    const setup = createRecordings()
    const findCueTime = vi.fn(setup.recordings.findCueTime)
    setup.recordings.findCueTime = findCueTime
    const { tab } = open(setup)
    await tab.content.firstRead

    expect(await tab.navigation.seekToSpans()).toBeNull()
    expect(findCueTime).not.toHaveBeenCalled()

    setup.recordings.findCueTime = () => Promise.reject(new Error('lookup failed'))
    expect(await tab.navigation.seekToSpans({ start: 1, end: 5 })).toBeNull()
    expect(tab.content.error.value).toBe('Numen is not responding; retrying')

    let rejectLookup!: (err: Error) => void
    setup.recordings.findCueTime = () =>
      new Promise<number | null>((_, reject) => {
        rejectLookup = reject
      })
    tab.content.error.value = ''
    const pendingSeek = tab.navigation.seekToSpans({ start: 1, end: 5 })
    await flush()
    tab.lifecycle.close()
    rejectLookup(new Error('closed lookup failed'))
    expect(await pendingSeek).toBeNull()
    expect(tab.content.error.value).toBe('')

    const afterCloseSpy = vi.fn(() => Promise.resolve(100))
    setup.recordings.findCueTime = afterCloseSpy
    expect(await tab.navigation.seekToSpans({ start: 1, end: 5 })).toBeNull()
    expect(afterCloseSpy).not.toHaveBeenCalled()
  })

  it('updates following, reloads while dropping pending edits, and reports failure only while open', async () => {
    const { tab, state } = open(createRecordings(), 50)
    await tab.content.firstRead

    tab.content.setFollowing(false)
    expect(tab.content.following.value).toBe(false)
    tab.content.setFollowing(true)
    expect(tab.content.following.value).toBe(true)

    vi.useFakeTimers()
    try {
      tab.draft.setProse('Pending edit.\nLine two.')
      state.cues = [{ text: 'Reloaded.', from: 0, to: 1_000 }]
      tab.content.reload()
      await vi.advanceTimersByTimeAsync(60)

      expect(state.writes).toStrictEqual([])
      expect(tab.content.cues.value).toStrictEqual([{ text: 'Reloaded.', from: 0, to: 1_000 }])
    } finally {
      vi.useRealTimers()
    }

    tab.lifecycle.reportFailure(new Error('open error'))
    expect(tab.content.error.value).toBe('Numen is not responding; retrying')

    tab.content.error.value = ''
    tab.lifecycle.close()
    tab.lifecycle.reportFailure(new Error('closed error'))
    expect(tab.content.error.value).toBe('')
  })

  it('flushes pending draft, pauses playback, stops change watching, and clears prose on close', async () => {
    const { tab, state, player } = open(createRecordings(), 10_000)
    await tab.content.firstRead
    const pauseSpy = vi.spyOn(player, 'pause')
    ;(player.state.isPlaying as Ref<boolean>).value = true
    const savedOnChange = state.onChange!

    tab.draft.setProse('The first thing said.\nEdited before close.')
    const readsBefore = state.reads

    tab.lifecycle.close()
    await flush()

    expect(state.writes).toStrictEqual([
      [CUES[0], { text: 'Edited before close.', from: 83_000, to: 85_000 }],
    ])
    expect(pauseSpy).toHaveBeenCalledOnce()
    expect(state.onChange).toBeNull()
    expect(tab.draft.prose.value).toBe('')

    savedOnChange()
    await flush()
    expect(state.reads).toBe(readsBefore)
  })
})
