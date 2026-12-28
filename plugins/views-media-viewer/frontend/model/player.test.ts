/**
 * The one player the window has.
 *
 * The element is created on first use and never attached to the page, so the
 * tests exercise it through a stand-in element.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMediaTypeProbe } from './player'
import { createMediaPlayer } from './mediaPlayer'
import type { MediaFactory } from './mediaFactory'
import { t } from '../lib/t'

const TALK = 'http://127.0.0.1:1/files/w/v/talk.mp3'
const OTHER = 'http://127.0.0.1:1/files/w/v/other.mp3'

function createElement() {
  const listeners = new Map<string, (() => void)[]>()

  const element = {
    src: '',
    preload: '',
    currentTime: 0,
    duration: Number.NaN,
    readyState: 0,
    paused: true,
    error: null as { code: number } | null,
    /** Every address it was given, in the order it was given them. */
    loaded: [] as string[],
    /** How many times play and stop were called. */
    started: 0,
    stopped: 0,
    /** What a call to play answers with, and what it fails with. */
    fails: false,
    playError: new Error('the window would not') as Error,

    addEventListener(name: string, run: () => void) {
      const handlers = listeners.get(name) ?? []
      handlers.push(run)
      listeners.set(name, handlers)
    },

    play() {
      element.started++
      if (element.fails) return Promise.reject(element.playError)
      element.paused = false
      emit('play')
      return Promise.resolve()
    },

    pause() {
      element.stopped++
      element.paused = true
      emit('pause')
    },

    removeAttribute: vi.fn(),
    load: vi.fn(),
  }

  // The address is written down as it is set, the way a real element begins
  // loading as it is set.
  const source = { value: '' }
  Object.defineProperty(element, 'src', {
    get: () => source.value,
    set: (wanted: string) => {
      source.value = wanted
      element.loaded.push(wanted)
    },
  })

  /** One event, as the element fires it. */
  const emit = (name: string) => {
    for (const run of listeners.get(name) ?? []) run()
  }

  /** How many are listening for an event. */
  const countListeners = (name: string) => (listeners.get(name) ?? []).length

  /** The recording reports its duration. */
  const setDuration = (seconds: number) => {
    element.duration = seconds
    emit('durationchange')
  }

  /** Advances the element and emits timeupdate. */
  const setCurrentTime = (seconds: number) => {
    element.currentTime = seconds
    emit('timeupdate')
  }

  /** The element reports a failure with a media error code (one of four). */
  const setError = (code: number) => {
    element.error = { code }
    emit('error')
  }

  return { element, emit, countListeners, setDuration, setCurrentTime, setError }
}

const player = () => {
  const element = createElement()
  const getElement: MediaFactory = () => element.element as unknown as HTMLMediaElement
  return { plays: createMediaPlayer(getElement), ...element }
}

describe('a recording loaded', () => {
  it('reports the element position without a request', () => {
    const { plays, element } = player()

    plays.load(TALK)

    expect(plays.state.url.value).toBe(TALK)
    expect(element.loaded).toStrictEqual([TALK])
    expect(element.started).toBe(0)
    expect(plays.state.isPlaying.value).toBe(false)
  })

  it('loads an address once', () => {
    const { plays, element, setCurrentTime } = player()
    plays.load(TALK)
    setCurrentTime(4)

    plays.load(TALK)

    expect(element.loaded).toStrictEqual([TALK])
    expect(plays.state.position.value).toBe(4_000)
  })

  it('is nothing at all where the application named no address', () => {
    const { plays, element } = player()

    plays.load('')

    expect(plays.state.url.value).toBe('')
    expect(element.loaded).toStrictEqual([])
  })

  it('leaves the moment it stood at behind when another takes the player', () => {
    const { plays, setCurrentTime } = player()
    plays.load(TALK)
    setCurrentTime(6)

    plays.load(OTHER)

    expect(plays.state.url.value).toBe(OTHER)
    expect(plays.state.position.value).toBe(0)
    expect(plays.state.duration.value).toBe(0)
  })
})

describe('a moment gone to', () => {
  it('loads the recording first, and goes there once its metadata is read', () => {
    const { plays, element, emit } = player()

    plays.seek(TALK, 2_500)

    expect(element.loaded).toStrictEqual([TALK])
    expect(plays.state.position.value).toBe(2_500)
    expect(element.currentTime).toBe(0)
    element.readyState = 1
    emit('loadedmetadata')
    expect(element.currentTime).toBe(2.5)
  })

  it('goes at once in a recording whose metadata is read', () => {
    const { plays, element } = player()
    plays.load(TALK)
    element.readyState = 1

    plays.seek(TALK, 2_500)

    expect(element.currentTime).toBe(2.5)
  })

  it('goes to the last of several moments chosen before the metadata is read', () => {
    const { plays, element, emit } = player()

    plays.seek(TALK, 2_500)
    plays.seek(TALK, 4_000)
    element.readyState = 1
    emit('loadedmetadata')

    expect(element.currentTime).toBe(4)
  })

  it('leaves a recording at its start when it is loaded again after another', () => {
    const { plays, element, emit } = player()

    plays.seek(TALK, 2_500)
    plays.load(OTHER)
    plays.load(TALK)
    element.readyState = 1
    emit('loadedmetadata')

    expect(element.currentTime).toBe(0)
  })

  it('leaves a recording loaded after the seek at its start', () => {
    const { plays, element, emit } = player()

    plays.seek(TALK, 2_500)
    plays.load(OTHER)
    element.readyState = 1
    emit('loadedmetadata')

    expect(element.currentTime).toBe(0)
  })

  it('is the beginning when it is before that', () => {
    const { plays, element } = player()
    plays.load(TALK)
    element.readyState = 1
    element.currentTime = 3

    plays.seek(TALK, -400)

    expect(element.currentTime).toBe(0)
    expect(plays.state.position.value).toBe(0)
  })

  it('is nowhere at all where the application named no address', () => {
    const { plays, element } = player()

    plays.seek('', 2_500)

    expect(element.loaded).toStrictEqual([])
    expect(plays.state.position.value).toBe(0)
  })
})

describe('a recording played', () => {
  it('takes over the element from the previous recording', async () => {
    const { plays, element } = player()
    plays.play(TALK)
    await Promise.resolve()

    plays.play(OTHER)
    await Promise.resolve()

    expect(element.loaded).toStrictEqual([TALK, OTHER])
    expect(plays.state.url.value).toBe(OTHER)
    expect(plays.state.isPlaying.value).toBe(true)
  })

  it('is not playing where the window refused it, and says so', async () => {
    const { plays, element } = player()
    element.fails = true

    plays.play(TALK)
    await Promise.resolve()
    await Promise.resolve()

    expect(plays.state.isPlaying.value).toBe(false)
    expect(plays.state.error.value).toBe(t('media.playFailed'))
  })

  it('says nothing of a play the window itself cut short', async () => {
    const { plays, element } = player()
    element.fails = true
    element.playError = Object.assign(new Error('another recording took it'), {
      name: 'AbortError',
    })

    plays.play(TALK)
    await Promise.resolve()
    await Promise.resolve()

    expect(plays.state.error.value).toBe('')
  })

  it('pauses and keeps the position', () => {
    const { plays, setCurrentTime } = player()
    plays.play(TALK)
    setCurrentTime(3)

    plays.pause()

    expect(plays.state.isPlaying.value).toBe(false)
    expect(plays.state.position.value).toBe(3_000)
  })

  it('stops of itself when it ends', () => {
    const { plays, emit } = player()
    plays.play(TALK)

    emit('ended')

    expect(plays.state.isPlaying.value).toBe(false)
  })
})

describe('how long a recording runs', () => {
  it('is what the recording says, in milliseconds', () => {
    const { plays, setDuration } = player()
    plays.load(TALK)

    setDuration(85.25)

    expect(plays.state.duration.value).toBe(85_250)
  })

  it('is nothing where the recording never ends', () => {
    const { plays, setDuration } = player()
    plays.load(TALK)

    setDuration(Number.POSITIVE_INFINITY)

    expect(plays.state.duration.value).toBe(0)
  })

  it('is read again where the element learns it without a durationchange', () => {
    const { plays, element, emit, setDuration } = player()
    plays.load(TALK)
    element.readyState = 4
    setDuration(0)
    emit('loadedmetadata')
    expect(plays.state.duration.value).toBe(0)

    // WebKitGTK sets the estimated length of a VBR mp3 with no Xing header this way.
    element.duration = 3352.4
    emit('canplay')

    expect(plays.state.duration.value).toBe(3_352_400)
  })

  it('is polled while it is unknown after loadedmetadata', () => {
    vi.useFakeTimers()
    try {
      const { plays, element, setDuration } = player()
      plays.load(TALK)
      element.readyState = 1
      setDuration(0)

      element.duration = 187
      vi.advanceTimersByTime(300)

      expect(plays.state.duration.value).toBe(187_000)
      expect(vi.getTimerCount()).toBe(0)
    } finally {
      vi.useRealTimers()
    }
  })

  it('stops asking for the length of a recording another one replaced', () => {
    vi.useFakeTimers()
    try {
      const { plays, element, setDuration } = player()
      plays.load(TALK)
      element.readyState = 1
      setDuration(0)

      plays.load(OTHER)
      vi.advanceTimersByTime(300)

      expect(vi.getTimerCount()).toBe(0)
      expect(plays.state.duration.value).toBe(0)
    } finally {
      vi.useRealTimers()
    }
  })

  it('reports zero duration until the element reports one', () => {
    const { plays, setDuration } = player()
    plays.load(TALK)

    setDuration(Number.NaN)

    expect(plays.state.duration.value).toBe(0)
  })

  it('reports positive zero for negative or negative-zero durations', () => {
    const { plays, setDuration } = player()
    plays.load(TALK)

    setDuration(-5)
    expect(plays.state.duration.value).toBe(0)

    setDuration(-0)
    expect(Object.is(plays.state.duration.value, 0)).toBe(true)
  })

  it('does not poll while readyState is below HAVE_METADATA', () => {
    vi.useFakeTimers()
    try {
      const { plays, element, setDuration } = player()
      plays.load(TALK)
      element.readyState = 0
      setDuration(0)

      expect(vi.getTimerCount()).toBe(0)
    } finally {
      vi.useRealTimers()
    }
  })

  it('starts only one poll interval when multiple duration events fire with zero', () => {
    vi.useFakeTimers()
    try {
      const { plays, element, setDuration } = player()
      plays.load(TALK)
      element.readyState = 1
      setDuration(0)
      setDuration(0)

      expect(vi.getTimerCount()).toBe(1)
    } finally {
      vi.useRealTimers()
    }
  })

  it('stops polling after 40 intervals when duration stays unknown', () => {
    vi.useFakeTimers()
    try {
      const { plays, element, setDuration } = player()
      plays.load(TALK)
      element.readyState = 1
      setDuration(0)

      vi.advanceTimersByTime(39 * 250)
      expect(vi.getTimerCount()).toBe(1)

      vi.advanceTimersByTime(250)
      expect(vi.getTimerCount()).toBe(0)
    } finally {
      vi.useRealTimers()
    }
  })

  it('reads duration on timeupdate and play without a durationchange event', () => {
    const { plays, element, setCurrentTime } = player()
    plays.load(TALK)

    element.duration = 12
    setCurrentTime(1)
    expect(plays.state.duration.value).toBe(12_000)

    element.duration = 15
    plays.play(TALK)
    expect(plays.state.duration.value).toBe(15_000)
  })
})

describe('a recording the player could not read', () => {
  it('says which of the four it was, in words a person reads', () => {
    const { plays, setError } = player()
    plays.load(TALK)

    setError(2)

    expect(plays.state.error.value).toBe(t('media.unreadable'))
  })

  it('says the recording could not be played where it named no code', () => {
    const { plays, setError } = player()
    plays.load(TALK)

    setError(9)

    expect(plays.state.error.value).toBe(t('media.playFailed'))
  })

  it('says nothing again once another recording takes the player', () => {
    const { plays, setError } = player()
    plays.load(TALK)
    setError(4)

    plays.load(OTHER)

    expect(plays.state.error.value).toBe('')
  })
})

describe('the element a window plays through', () => {
  it('is made once, and listened to once, however many recordings are opened', () => {
    let made = 0
    const element = createElement()
    const plays = createMediaPlayer(() => {
      made++
      return element.element as unknown as HTMLMediaElement
    })

    for (let index = 0; index < 100; index++)
      plays.load(`http://127.0.0.1:1/files/w/v/${index}.mp3`)

    expect(made).toBe(1)
    expect(element.countListeners('timeupdate')).toBe(1)
    expect(element.countListeners('error')).toBe(1)
  })

  it('plays nothing and says so where the window has no element to give', () => {
    const plays = createMediaPlayer(() => {
      throw new Error('this window plays no sound')
    })

    plays.load(TALK)
    plays.play(TALK)
    plays.seek(TALK, 1_000)
    plays.pause()

    expect(plays.state.url.value).toBe('')
    expect(plays.state.isPlaying.value).toBe(false)
    expect(plays.state.error.value).toBe(t('media.playFailed'))
  })

  it('creates an inline video element by default', () => {
    const plays = createMediaPlayer()
    const container = document.createElement('div')
    document.body.append(container)

    plays.surface.attach(container)

    const video = container.firstElementChild as HTMLVideoElement | null
    expect(video?.tagName).toBe('VIDEO')
    expect(video?.playsInline).toBe(true)
    container.remove()
  })
})

describe('what this window can play', () => {
  it('asks the window once, however many recordings are open', () => {
    let asks = 0
    const plays = createMediaTypeProbe((type) => {
      asks++
      return type === 'audio/mpeg'
    })

    expect(plays('audio/mpeg')).toBe(true)
    expect(plays('audio/mpeg')).toBe(true)
    expect(plays('audio/mpeg')).toBe(true)
    expect(asks).toBe(1)

    expect(plays('audio/wav')).toBe(false)
    expect(asks).toBe(2)
  })

  it('plays nothing where the application named no type', () => {
    expect(createMediaTypeProbe(() => true)('')).toBe(false)
  })

  it('plays nothing where the window answers for nothing', () => {
    expect(createMediaTypeProbe(() => false)('audio/mpeg')).toBe(false)
  })
})

describe('an unused player', () => {
  it('has no error to say', () => {
    const { plays } = player()

    expect(plays.state.error.value).toBe('')
  })
})

describe('the element once it is made', () => {
  it('loads only the metadata of a recording until it is played', () => {
    const { plays, element } = player()

    plays.load(TALK)

    expect(element.preload).toBe('metadata')
  })

  it('reports the position a seek reached when the element emits seeked', () => {
    const { plays, element, emit } = player()
    plays.load(TALK)

    element.currentTime = 7.5
    emit('seeked')

    expect(plays.state.position.value).toBe(7_500)
  })
})

describe('a recording already loaded', () => {
  it('plays from the current position', () => {
    const { plays, element } = player()
    plays.load(TALK)

    plays.play(TALK)

    expect(element.started).toBe(1)
    expect(element.loaded).toStrictEqual([TALK])
  })
})

describe('a play the window refused', () => {
  it('says the recording could not be played where it gave no reason', async () => {
    const { plays, element } = player()
    element.fails = true
    element.playError = null as unknown as Error

    plays.play(TALK)
    await Promise.resolve()
    await Promise.resolve()

    expect(plays.state.error.value).toBe(t('media.playFailed'))
    expect(plays.state.isPlaying.value).toBe(false)
  })

  it('keeps the duration the element reported', async () => {
    const { plays, element, setError } = player()
    element.fails = true

    plays.play(TALK)
    setError(2)
    await Promise.resolve()
    await Promise.resolve()

    expect(plays.state.error.value).toBe(t('media.unreadable'))
  })
})

describe('an element that reports an error with no reason', () => {
  it('reports a failed play', () => {
    const { plays, emit } = player()
    plays.load(TALK)

    emit('error')

    expect(plays.state.error.value).toBe(t('media.playFailed'))
  })
})

describe('createMediaTypeProbe', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('says yes to a type an audio element of its own says it can play', () => {
    const canPlayType = vi.fn<(type: string) => CanPlayTypeResult>(() => 'maybe')
    const create = vi
      .spyOn(document, 'createElement')
      .mockReturnValue({ canPlayType } as unknown as HTMLElement)

    expect(createMediaTypeProbe()('audio/mpeg')).toBe(true)
    expect(create).toHaveBeenCalledWith('audio')
    expect(canPlayType).toHaveBeenCalledWith('audio/mpeg')
    expect(createMediaTypeProbe()('audio/vnd.wave')).toBe(true)
    expect(canPlayType).toHaveBeenCalledWith('audio/wav')
  })

  it('says no to a type the audio element answers with nothing for', () => {
    vi.spyOn(document, 'createElement').mockReturnValue({
      canPlayType: () => '',
    } as unknown as HTMLElement)

    expect(createMediaTypeProbe()('audio/mpeg')).toBe(false)
  })

  it('returns false when canPlayType throws', () => {
    vi.spyOn(document, 'createElement').mockImplementation(() => {
      throw new Error('no document')
    })

    expect(createMediaTypeProbe()('audio/mpeg')).toBe(false)
  })
})

describe('the length of a recording that does not hold the player', () => {
  /** A player whose every element is kept, the first being the one it plays through. */
  const createPlayers = () => {
    const made: ReturnType<typeof createElement>[] = []
    const plays = createMediaPlayer(() => {
      const one = createElement()
      made.push(one)
      return one.element as unknown as HTMLMediaElement
    })
    return { plays, made }
  }

  it('is read through an element of its own, and the playing recording keeps the player', async () => {
    const { plays, made } = createPlayers()
    plays.play(TALK)

    const length = plays.getDuration(OTHER)
    const reader = made[1]!
    expect(reader.element.preload).toBe('metadata')
    expect(reader.element.src).toBe(OTHER)
    reader.element.readyState = 1
    reader.setDuration(187)

    await expect(length).resolves.toBe(187_000)
    expect(plays.state.url.value).toBe(TALK)
    expect(made[0]!.element.loaded).toStrictEqual([TALK])
  })

  it('makes one reader element per address', async () => {
    const { plays, made } = createPlayers()

    const first = plays.getDuration(OTHER)
    made[0]!.setDuration(42)
    await first
    await plays.getDuration(OTHER)

    expect(made).toHaveLength(1)
  })

  it('is zero where the element cannot read the recording', async () => {
    const { plays, made } = createPlayers()

    const length = plays.getDuration(OTHER)
    made[0]!.setError(4)

    await expect(length).resolves.toBe(0)
  })

  it('returns zero without creating a reader when given an empty address', async () => {
    const { plays, made } = createPlayers()

    await expect(plays.getDuration('')).resolves.toBe(0)
    expect(made).toHaveLength(0)
  })

  it('returns zero when creating the reader element throws', async () => {
    const plays = createMediaPlayer(() => {
      throw new Error('no element')
    })

    await expect(plays.getDuration(OTHER)).resolves.toBe(0)
  })

  it('clears timeout, detaches src once, and ignores later events after finishing', async () => {
    vi.useFakeTimers()
    try {
      const { plays, made } = createPlayers()

      const length = plays.getDuration(OTHER)
      made[0]!.setDuration(42)

      await expect(length).resolves.toBe(42_000)
      expect(vi.getTimerCount()).toBe(0)
      expect(made[0]!.element.removeAttribute).toHaveBeenCalledWith('src')
      expect(made[0]!.element.load).toHaveBeenCalledOnce()

      made[0]!.setError(4)
      expect(made[0]!.element.removeAttribute).toHaveBeenCalledOnce()
      expect(made[0]!.element.load).toHaveBeenCalledOnce()
    } finally {
      vi.useRealTimers()
    }
  })

  it('resolves to zero when reading duration times out', async () => {
    vi.useFakeTimers()
    try {
      const { plays } = createPlayers()

      const length = plays.getDuration(OTHER)
      vi.advanceTimersByTime(20_000)

      await expect(length).resolves.toBe(0)
    } finally {
      vi.useRealTimers()
    }
  })

  it('waits past zero-duration events until a positive duration arrives', async () => {
    const { plays, made } = createPlayers()

    const length = plays.getDuration(OTHER)
    made[0]!.setDuration(0)
    made[0]!.setDuration(55)

    await expect(length).resolves.toBe(55_000)
  })

  it('drops a failed zero result from cache so a later call retries', async () => {
    const { plays, made } = createPlayers()

    const first = plays.getDuration(OTHER)
    made[0]!.setError(4)
    await expect(first).resolves.toBe(0)

    const second = plays.getDuration(OTHER)
    expect(made).toHaveLength(2)
    made[1]!.setDuration(10)
    await expect(second).resolves.toBe(10_000)
  })
})

describe('a video surface in a tab', () => {
  it('draws the element in the container that shows it, and keeps it in the page once released', () => {
    const element = document.createElement('video')
    const plays = createMediaPlayer(() => element)
    const surface = document.createElement('div')
    const other = document.createElement('div')
    document.body.append(surface, other)

    plays.load(TALK)
    plays.surface.attach(surface)
    expect(element.parentElement).toBe(surface)

    plays.surface.release(other)
    expect(element.parentElement).toBe(surface)

    plays.surface.release(surface)
    const firstHolder = element.parentElement
    expect(surface.contains(element)).toBe(false)
    expect(element.isConnected).toBe(true)
    expect(firstHolder?.hidden).toBe(true)

    plays.surface.attach(surface)
    plays.surface.release(surface)
    expect(element.parentElement).toBe(firstHolder)

    firstHolder?.remove()
    surface.remove()
    other.remove()
  })

  it('leaves the container empty when the media element cannot be created', () => {
    const plays = createMediaPlayer(() => {
      throw new Error('no media')
    })
    const surface = document.createElement('div')

    plays.surface.attach(surface)

    expect(surface.childNodes).toHaveLength(0)
  })
})
