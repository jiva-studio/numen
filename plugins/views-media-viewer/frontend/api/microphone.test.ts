import { afterEach, describe, expect, it, vi } from 'vitest'
import { BAR_COUNT, openMicrophone } from './microphone'

interface FakeRecorderInstance {
  state: 'inactive' | 'recording' | 'paused'
  mimeType: string
  ondataavailable: ((event: { data: Blob }) => void) | null
  onerror: (() => void) | null
  onstop: (() => Promise<void> | void) | null
  start: ReturnType<typeof vi.fn>
  pause: ReturnType<typeof vi.fn>
  resume: ReturnType<typeof vi.fn>
  stop: ReturnType<typeof vi.fn>
}

interface SetupOptions {
  supportedTypes?: readonly string[]
  recorderMimeType?: string
  getUserMediaError?: Error
  recorderConstructorError?: Error
  closeError?: Error
  frequencyData?: readonly number[]
}

function setupEnvironment(options: SetupOptions = {}) {
  const supported = new Set(options.supportedTypes ?? ['audio/mp4'])
  const stopTrack = vi.fn()
  const stream = { getTracks: () => [{ stop: stopTrack }] }
  const getUserMedia = options.getUserMediaError
    ? vi.fn(() => Promise.reject(options.getUserMediaError))
    : vi.fn(() => Promise.resolve(stream))

  const analyser = {
    fftSize: 0,
    getByteFrequencyData: vi.fn((samples: Uint8Array) => {
      if (!options.frequencyData) return
      for (let index = 0; index < options.frequencyData.length; index++) {
        samples[index] = options.frequencyData[index]!
      }
    }),
  }
  const connect = vi.fn()
  const createMediaStreamSource = vi.fn((_mediaStream: unknown) => ({ connect }))
  const closeContext = vi.fn(() =>
    options.closeError ? Promise.reject(options.closeError) : Promise.resolve(),
  )

  let recorder: FakeRecorderInstance | undefined
  const recorderArgs: [unknown, unknown][] = []

  function FakeMediaRecorder(mediaStream: unknown, config: unknown): FakeRecorderInstance {
    recorderArgs.push([mediaStream, config])
    if (options.recorderConstructorError) throw options.recorderConstructorError
    const instance: FakeRecorderInstance = {
      state: 'inactive',
      mimeType: options.recorderMimeType ?? '',
      ondataavailable: null,
      onerror: null,
      onstop: null,
      start: vi.fn(() => {
        instance.state = 'recording'
      }),
      pause: vi.fn(() => {
        instance.state = 'paused'
      }),
      resume: vi.fn(() => {
        instance.state = 'recording'
      }),
      stop: vi.fn(() => {
        instance.state = 'inactive'
      }),
    }
    recorder = instance
    return instance
  }
  FakeMediaRecorder.isTypeSupported = (type: string) => supported.has(type)

  class FakeAudioContext {
    createAnalyser() {
      return analyser
    }
    createMediaStreamSource(mediaStream: unknown) {
      return createMediaStreamSource(mediaStream)
    }
    close() {
      return closeContext()
    }
  }

  vi.stubGlobal('navigator', { mediaDevices: { getUserMedia } })
  vi.stubGlobal('MediaRecorder', FakeMediaRecorder)
  vi.stubGlobal('AudioContext', FakeAudioContext)

  return {
    stream,
    stopTrack,
    getUserMedia,
    analyser,
    connect,
    createMediaStreamSource,
    closeContext,
    recorderArgs,
    getRecorder: () => recorder!,
  }
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('openMicrophone', () => {
  it('fails when navigator.mediaDevices.getUserMedia is unavailable', async () => {
    setupEnvironment()
    vi.stubGlobal('navigator', {})

    const result = await openMicrophone({ complete: vi.fn(), fail: vi.fn() })

    expect(result).toStrictEqual({
      ok: false,
      error: 'Microphone recording is unavailable in this window',
    })
  })

  it('fails when MediaRecorder is unavailable', async () => {
    setupEnvironment()
    vi.stubGlobal('MediaRecorder', undefined)

    const result = await openMicrophone({ complete: vi.fn(), fail: vi.fn() })

    expect(result).toStrictEqual({
      ok: false,
      error: 'Microphone recording is unavailable in this window',
    })
  })

  it('fails without requesting media when no recording format is supported', async () => {
    const env = setupEnvironment({ supportedTypes: [] })

    const result = await openMicrophone({ complete: vi.fn(), fail: vi.fn() })

    expect(result).toStrictEqual({
      ok: false,
      error: 'No supported audio recording format is available',
    })
    expect(env.getUserMedia).not.toHaveBeenCalled()
  })

  it.each(['audio/mp4', 'audio/ogg;codecs=opus', 'audio/webm;codecs=opus'])(
    'selects supported format %s and configures audio capture',
    async (mimeType) => {
      const env = setupEnvironment({ supportedTypes: [mimeType] })

      const result = await openMicrophone({ complete: vi.fn(), fail: vi.fn() })

      expect(result.ok).toBe(true)
      expect(env.getUserMedia).toHaveBeenCalledWith({ audio: true })
      expect(env.recorderArgs).toStrictEqual([[env.stream, { mimeType }]])
      expect(env.analyser.fftSize).toBe(BAR_COUNT * 2)
      expect(env.createMediaStreamSource).toHaveBeenCalledWith(env.stream)
      expect(env.connect).toHaveBeenCalledWith(env.analyser)
      expect(env.getRecorder().start).toHaveBeenCalledWith(250)
    },
  )

  it('reads normalized frequency levels from the analyser', async () => {
    const env = setupEnvironment({ frequencyData: [255, 51, 0] })
    const result = await openMicrophone({ complete: vi.fn(), fail: vi.fn() })
    expect(result.ok).toBe(true)
    if (!result.ok) return

    const levels = result.value.readLevels()

    expect(env.analyser.getByteFrequencyData).toHaveBeenCalledOnce()
    expect(levels).toHaveLength(BAR_COUNT)
    expect(levels[0]).toBe(100)
    expect(levels[1]).toBe(20)
    expect(levels[2]).toBe(0)
  })

  it('forwards pause, resume, and stop to the recorder', async () => {
    const env = setupEnvironment()
    const result = await openMicrophone({ complete: vi.fn(), fail: vi.fn() })
    expect(result.ok).toBe(true)
    if (!result.ok) return

    result.value.pause()
    result.value.resume()
    result.value.stop()

    expect(env.getRecorder().pause).toHaveBeenCalledOnce()
    expect(env.getRecorder().resume).toHaveBeenCalledOnce()
    expect(env.getRecorder().stop).toHaveBeenCalledOnce()
  })

  it('completes with fallback mimeType when recorder.mimeType is empty', async () => {
    const env = setupEnvironment({ supportedTypes: ['audio/mp4'], recorderMimeType: '' })
    const complete = vi.fn<(audio: Blob) => Promise<void>>(() => Promise.resolve())
    const fail = vi.fn()
    const result = await openMicrophone({ complete, fail })
    expect(result.ok).toBe(true)

    env.getRecorder().ondataavailable?.({ data: new Blob(['sound']) })
    await env.getRecorder().onstop?.()

    expect(complete).toHaveBeenCalledOnce()
    const blob = complete.mock.calls[0]?.[0]
    expect(blob?.type).toBe('audio/mp4')
    expect(fail).not.toHaveBeenCalled()
    expect(env.stopTrack).toHaveBeenCalledOnce()
    expect(env.closeContext).toHaveBeenCalledOnce()
  })

  it('prefers recorder.mimeType over the negotiated mimeType when present', async () => {
    const env = setupEnvironment({
      supportedTypes: ['audio/mp4'],
      recorderMimeType: 'audio/webm',
    })
    const complete = vi.fn<(audio: Blob) => Promise<void>>(() => Promise.resolve())
    const result = await openMicrophone({ complete, fail: vi.fn() })
    expect(result.ok).toBe(true)

    env.getRecorder().ondataavailable?.({ data: new Blob(['sound']) })
    await env.getRecorder().onstop?.()

    const blob = complete.mock.calls[0]?.[0]
    expect(blob?.type).toBe('audio/webm')
  })

  it('ignores empty chunks and fails when no audio was captured', async () => {
    const env = setupEnvironment()
    const complete = vi.fn(() => Promise.resolve())
    const fail = vi.fn()
    const result = await openMicrophone({ complete, fail })
    expect(result.ok).toBe(true)

    env.getRecorder().ondataavailable?.({ data: new Blob([]) })
    await env.getRecorder().onstop?.()

    expect(complete).not.toHaveBeenCalled()
    expect(fail).toHaveBeenCalledWith('The microphone captured no audio')
  })

  it('releases resources and fails on recorder error without invoking onstop', async () => {
    const env = setupEnvironment()
    const complete = vi.fn(() => Promise.resolve())
    const fail = vi.fn()
    const result = await openMicrophone({ complete, fail })
    expect(result.ok).toBe(true)

    env.getRecorder().onerror?.()

    expect(env.getRecorder().onstop).toBeNull()
    expect(env.stopTrack).toHaveBeenCalledOnce()
    expect(env.closeContext).toHaveBeenCalledOnce()
    expect(fail).toHaveBeenCalledWith('Microphone recording failed')
    expect(complete).not.toHaveBeenCalled()
  })

  it('stops an active recorder and releases resources on cancel', async () => {
    const env = setupEnvironment()
    const result = await openMicrophone({ complete: vi.fn(), fail: vi.fn() })
    expect(result.ok).toBe(true)
    if (!result.ok) return

    result.value.cancel()

    expect(env.getRecorder().onstop).toBeNull()
    expect(env.getRecorder().stop).toHaveBeenCalledOnce()
    expect(env.stopTrack).toHaveBeenCalledOnce()
    expect(env.closeContext).toHaveBeenCalledOnce()
  })

  it('does not stop an inactive recorder on cancel', async () => {
    const env = setupEnvironment()
    const result = await openMicrophone({ complete: vi.fn(), fail: vi.fn() })
    expect(result.ok).toBe(true)
    if (!result.ok) return

    env.getRecorder().state = 'inactive'
    result.value.cancel()

    expect(env.getRecorder().onstop).toBeNull()
    expect(env.getRecorder().stop).not.toHaveBeenCalled()
    expect(env.stopTrack).toHaveBeenCalledOnce()
    expect(env.closeContext).toHaveBeenCalledOnce()
  })

  it('reports AudioContext close failure via fail callback', async () => {
    const env = setupEnvironment({ closeError: new Error('close failed') })
    const fail = vi.fn()
    const result = await openMicrophone({ complete: vi.fn(), fail })
    expect(result.ok).toBe(true)
    if (!result.ok) return

    result.value.cancel()
    await Promise.resolve()
    await Promise.resolve()

    expect(fail).toHaveBeenCalledWith('Numen is not responding; retrying')
    expect(env.closeContext).toHaveBeenCalledOnce()
  })

  it('returns failure cleanly when getUserMedia rejects before stream exists', async () => {
    setupEnvironment({ getUserMediaError: new Error('Permission denied') })

    const result = await openMicrophone({ complete: vi.fn(), fail: vi.fn() })

    expect(result).toStrictEqual({ ok: false, error: 'Numen is not responding; retrying' })
  })

  it('releases the stream when MediaRecorder construction throws before AudioContext exists', async () => {
    const env = setupEnvironment({ recorderConstructorError: new Error('recorder failed') })

    const result = await openMicrophone({ complete: vi.fn(), fail: vi.fn() })

    expect(result).toStrictEqual({ ok: false, error: 'Numen is not responding; retrying' })
    expect(env.stopTrack).toHaveBeenCalledOnce()
  })
})
