import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { asFailure, asValue, type Result } from '@numen/plugin-sdk'
import { BAR_COUNT } from '../api/microphone'
import type { RecorderTab } from '../api/saveRecording'
import { useMediaRecording } from './useMediaRecording'

interface FakeRecorder {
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

interface EnvOptions {
  deferGetUserMedia?: boolean
  getUserMediaError?: Error
  frequencyData?: readonly number[]
}

function setupBrowserEnv(options: EnvOptions = {}) {
  const stopTrack = vi.fn()
  const stream = { getTracks: () => [{ stop: stopTrack }] }
  let resolveMedia!: (value: typeof stream) => void
  const createGetUserMedia = () => {
    if (options.getUserMediaError) return vi.fn(() => Promise.reject(options.getUserMediaError))
    if (!options.deferGetUserMedia) return vi.fn(() => Promise.resolve(stream))
    return vi.fn(
      () =>
        new Promise<typeof stream>((resolve) => {
          resolveMedia = resolve
        }),
    )
  }
  const getUserMedia = createGetUserMedia()

  const frequencyData = options.frequencyData ?? [255, 51, 0]
  const analyser = {
    fftSize: 0,
    getByteFrequencyData: vi.fn((samples: Uint8Array) => {
      for (let index = 0; index < frequencyData.length; index++) {
        samples[index] = frequencyData[index]!
      }
    }),
  }

  let recorder: FakeRecorder | undefined

  function FakeMediaRecorder(): FakeRecorder {
    const instance: FakeRecorder = {
      state: 'inactive',
      mimeType: 'audio/mp4',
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
  FakeMediaRecorder.isTypeSupported = (type: string) => type === 'audio/mp4'

  class FakeAudioContext {
    createAnalyser() {
      return analyser
    }
    createMediaStreamSource() {
      return { connect: vi.fn() }
    }
    close() {
      return Promise.resolve()
    }
  }

  let objectUrlCount = 0
  const createObjectURL = vi.fn(() => `blob:audio-${++objectUrlCount}`)
  const revokeObjectURL = vi.fn()

  vi.stubGlobal('navigator', { mediaDevices: { getUserMedia } })
  vi.stubGlobal('MediaRecorder', FakeMediaRecorder)
  vi.stubGlobal('AudioContext', FakeAudioContext)
  vi.stubGlobal('URL', { createObjectURL, revokeObjectURL })

  return {
    stopTrack,
    getUserMedia,
    resolveMedia: () => resolveMedia(stream),
    createObjectURL,
    revokeObjectURL,
    getRecorder: () => recorder!,
  }
}

function mountRecording(getTab: () => RecorderTab | undefined) {
  let api!: ReturnType<typeof useMediaRecording>
  const Host = defineComponent({
    setup() {
      api = useMediaRecording(getTab)
      return () => null
    },
  })
  const wrapper = mount(Host)
  return { api, wrapper }
}

function createFakeTab(
  saveImpl: (audio: Blob, startedAt: string) => Promise<Result<string, string>> = async () =>
    asValue('Talks/rec.m4a'),
  openImpl: (path: string) => Promise<void> = async () => undefined,
) {
  const save = vi.fn(saveImpl)
  const open = vi.fn(openImpl)
  const tab: RecorderTab = { save, open }
  return { tab, save, open }
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  vi.useRealTimers()
})

describe('useMediaRecording', () => {
  it('starts idle with zeroed bars and ignores no-op actions', async () => {
    const env = setupBrowserEnv()
    const { tab, save } = createFakeTab()
    const { api, wrapper } = mountRecording(() => tab)

    expect(api.status.value).toBe('idle')
    expect(api.elapsedMs.value).toBe(0)
    expect(api.bars.value).toStrictEqual(Array<number>(BAR_COUNT).fill(0))
    expect(api.recordedAudioUrl.value).toBe('')
    expect(api.errorMessage.value).toBe('')
    expect(api.isRecording.value).toBe(false)

    await api.onRecordAction('pause')
    await api.onRecordAction('resume')
    await api.onRecordAction('stop')
    await api.onRecordAction('reset')
    await api.save()

    expect(api.status.value).toBe('idle')
    expect(env.revokeObjectURL).not.toHaveBeenCalled()
    expect(save).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('tracks elapsed time and meter levels across start, pause, resume, stop, and save', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-19T14:00:00.000Z'))
    const env = setupBrowserEnv({ deferGetUserMedia: true })
    const { tab, save, open } = createFakeTab()
    const { api, wrapper } = mountRecording(() => tab)

    const starting = api.onRecordAction('start')
    expect(api.status.value).toBe('starting')
    expect(api.isRecording.value).toBe(false)

    await api.onRecordAction('start')
    expect(env.getUserMedia).toHaveBeenCalledOnce()

    env.resolveMedia()
    await starting
    expect(api.status.value).toBe('recording')
    expect(api.isRecording.value).toBe(true)

    await api.onRecordAction('resume')
    expect(env.getRecorder().resume).not.toHaveBeenCalled()

    vi.advanceTimersByTime(250)
    expect(api.elapsedMs.value).toBe(200)
    expect(api.bars.value[0]).toBe(100)
    expect(api.bars.value[1]).toBe(20)

    await api.onRecordAction('pause')
    expect(env.getRecorder().pause).toHaveBeenCalledOnce()
    expect(api.status.value).toBe('paused')
    expect(api.isRecording.value).toBe(false)
    expect(api.elapsedMs.value).toBe(250)
    expect(api.bars.value).toStrictEqual(Array<number>(BAR_COUNT).fill(0))
    expect(vi.getTimerCount()).toBe(0)

    await api.onRecordAction('pause')
    expect(env.getRecorder().pause).toHaveBeenCalledOnce()

    vi.advanceTimersByTime(500)
    expect(api.elapsedMs.value).toBe(250)

    await api.onRecordAction('resume')
    expect(env.getRecorder().resume).toHaveBeenCalledOnce()
    expect(api.status.value).toBe('recording')

    vi.advanceTimersByTime(150)
    expect(api.elapsedMs.value).toBe(350)
    expect(api.bars.value[0]).toBe(100)

    await api.onRecordAction('stop')
    expect(api.elapsedMs.value).toBe(400)
    expect(api.bars.value).toStrictEqual(Array<number>(BAR_COUNT).fill(0))
    expect(vi.getTimerCount()).toBe(0)
    expect(api.status.value).toBe('saving')
    expect(env.getRecorder().stop).toHaveBeenCalledOnce()

    env.getRecorder().ondataavailable?.({ data: new Blob(['audio']) })
    await env.getRecorder().onstop?.()

    expect(env.createObjectURL).toHaveBeenCalledOnce()
    expect(api.recordedAudioUrl.value).toBe('blob:audio-1')
    expect(save).toHaveBeenCalledWith(expect.any(Blob), '2026-11-19T14:00:00.000Z')
    expect(open).toHaveBeenCalledWith('Talks/rec.m4a')
    expect(api.status.value).toBe('stopped')
    wrapper.unmount()
  })

  it('keeps paused elapsed time unchanged when stopped from paused state', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-19T14:00:00.000Z'))
    setupBrowserEnv()
    const { tab } = createFakeTab()
    const { api, wrapper } = mountRecording(() => tab)

    await api.onRecordAction('start')
    vi.advanceTimersByTime(250)
    await api.onRecordAction('pause')
    expect(api.elapsedMs.value).toBe(250)

    vi.advanceTimersByTime(500)
    await api.onRecordAction('stop')
    expect(api.elapsedMs.value).toBe(250)
    wrapper.unmount()
  })

  it('resets recorded URL, elapsed time, error, and savedPath so a new recording saves again', async () => {
    vi.useFakeTimers()
    const env = setupBrowserEnv()
    const { tab, save } = createFakeTab()
    const { api, wrapper } = mountRecording(() => tab)

    await api.onRecordAction('start')
    vi.advanceTimersByTime(150)
    await api.onRecordAction('stop')
    env.getRecorder().ondataavailable?.({ data: new Blob(['first']) })
    await env.getRecorder().onstop?.()
    expect(api.recordedAudioUrl.value).toBe('blob:audio-1')
    expect(save).toHaveBeenCalledOnce()

    await api.onRecordAction('reset')
    expect(env.revokeObjectURL).toHaveBeenCalledWith('blob:audio-1')
    expect(api.recordedAudioUrl.value).toBe('')
    expect(api.elapsedMs.value).toBe(0)
    expect(api.errorMessage.value).toBe('')
    expect(api.status.value).toBe('idle')

    await api.save()
    expect(save).toHaveBeenCalledOnce()

    await api.onRecordAction('start')
    await api.onRecordAction('stop')
    env.getRecorder().ondataavailable?.({ data: new Blob(['second']) })
    await env.getRecorder().onstop?.()
    expect(save).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('reports missing vault, handles save failures, prevents concurrent saves, and retries open without re-saving', async () => {
    const env = setupBrowserEnv()
    const noVault = mountRecording(() => undefined)
    await noVault.api.onRecordAction('start')
    await noVault.api.onRecordAction('stop')
    env.getRecorder().ondataavailable?.({ data: new Blob(['audio']) })
    await env.getRecorder().onstop?.()
    expect(noVault.api.errorMessage.value).toBe('Numen is not responding; retrying')
    expect(noVault.api.status.value).toBe('stopped')
    noVault.wrapper.unmount()

    let resolveSave!: (result: Result<string, string>) => void
    const save = vi
      .fn<(audio: Blob, startedAt: string) => Promise<Result<string, string>>>()
      .mockResolvedValueOnce(asFailure('disk full'))
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveSave = resolve
          }),
      )
    const open = vi
      .fn<(path: string) => Promise<void>>()
      .mockRejectedValueOnce(new Error('open failed'))
      .mockResolvedValueOnce(undefined)

    const { api, wrapper } = mountRecording(() => ({ save, open }))
    await api.onRecordAction('start')
    await api.onRecordAction('stop')
    env.getRecorder().ondataavailable?.({ data: new Blob(['audio']) })
    await env.getRecorder().onstop?.()

    expect(api.errorMessage.value).toBe('Numen is not responding; retrying')
    expect(api.status.value).toBe('stopped')
    expect(open).not.toHaveBeenCalled()

    const retrySave = api.save()
    expect(api.status.value).toBe('saving')
    expect(api.errorMessage.value).toBe('')

    await api.save()
    expect(save).toHaveBeenCalledTimes(2)

    resolveSave(asValue('Talks/rec.m4a'))
    await retrySave
    expect(api.errorMessage.value).toBe('Numen is not responding; retrying')
    expect(api.status.value).toBe('stopped')

    await api.save()
    expect(save).toHaveBeenCalledTimes(2)
    expect(open).toHaveBeenCalledTimes(2)
    expect(open).toHaveBeenLastCalledWith('Talks/rec.m4a')
    expect(api.errorMessage.value).toBe('')
    expect(api.status.value).toBe('stopped')
    wrapper.unmount()
  })

  it('clears prior errors on retry and resets meter and status on runtime microphone failure', async () => {
    vi.useFakeTimers()
    setupBrowserEnv({ getUserMediaError: new Error('Permission denied') })
    const { tab } = createFakeTab()
    const { api, wrapper } = mountRecording(() => tab)

    await api.onRecordAction('start')
    expect(api.errorMessage.value).toBe('Numen is not responding; retrying')
    expect(api.status.value).toBe('idle')

    const env = setupBrowserEnv({ deferGetUserMedia: true })
    const retry = api.onRecordAction('start')
    expect(api.errorMessage.value).toBe('')
    expect(api.status.value).toBe('starting')

    env.resolveMedia()
    await retry
    vi.advanceTimersByTime(100)
    expect(api.bars.value[0]).toBe(100)

    env.getRecorder().onerror?.()
    expect(api.errorMessage.value).toBe('Microphone recording failed')
    expect(api.status.value).toBe('idle')
    expect(api.bars.value).toStrictEqual(Array<number>(BAR_COUNT).fill(0))
    expect(vi.getTimerCount()).toBe(0)

    await api.onRecordAction('stop')
    expect(env.getRecorder().stop).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('stops the meter when complete fires directly while recording', async () => {
    vi.useFakeTimers()
    const env = setupBrowserEnv()
    const { tab } = createFakeTab()
    const { api, wrapper } = mountRecording(() => tab)

    await api.onRecordAction('start')
    vi.advanceTimersByTime(100)
    expect(api.bars.value[0]).toBe(100)

    env.getRecorder().ondataavailable?.({ data: new Blob(['audio']) })
    await env.getRecorder().onstop?.()

    expect(api.bars.value).toStrictEqual(Array<number>(BAR_COUNT).fill(0))
    expect(vi.getTimerCount()).toBe(0)
    wrapper.unmount()
  })

  it('cancels microphone if unmounted while starting or recording', async () => {
    vi.useFakeTimers()
    const startingEnv = setupBrowserEnv({ deferGetUserMedia: true })
    const { tab } = createFakeTab()
    const first = mountRecording(() => tab)

    const startPromise = first.api.onRecordAction('start')
    first.wrapper.unmount()
    startingEnv.resolveMedia()
    await startPromise
    expect(startingEnv.getRecorder().stop).toHaveBeenCalledOnce()
    expect(startingEnv.stopTrack).toHaveBeenCalledOnce()
    expect(vi.getTimerCount()).toBe(0)

    const recordingEnv = setupBrowserEnv()
    const second = mountRecording(() => tab)
    await second.api.onRecordAction('start')
    second.wrapper.unmount()
    expect(recordingEnv.getRecorder().stop).toHaveBeenCalledOnce()
    expect(recordingEnv.revokeObjectURL).not.toHaveBeenCalled()
    expect(vi.getTimerCount()).toBe(0)
  })

  it('does not cancel while saving on unmount, skips object URL and tab open after unmount, and revokes URL on stopped unmount', async () => {
    const env = setupBrowserEnv()
    const { tab, save, open } = createFakeTab()
    const savingHost = mountRecording(() => tab)

    await savingHost.api.onRecordAction('start')
    await savingHost.api.onRecordAction('stop')
    expect(env.getRecorder().stop).toHaveBeenCalledOnce()

    savingHost.wrapper.unmount()
    expect(env.getRecorder().stop).toHaveBeenCalledOnce()
    expect(env.stopTrack).not.toHaveBeenCalled()

    env.getRecorder().ondataavailable?.({ data: new Blob(['audio']) })
    await env.getRecorder().onstop?.()
    await flushPromises()
    expect(env.createObjectURL).not.toHaveBeenCalled()
    expect(save).toHaveBeenCalledOnce()
    expect(open).not.toHaveBeenCalled()

    const stoppedHost = mountRecording(() => tab)
    await stoppedHost.api.onRecordAction('start')
    await stoppedHost.api.onRecordAction('stop')
    env.getRecorder().ondataavailable?.({ data: new Blob(['audio']) })
    await env.getRecorder().onstop?.()
    expect(stoppedHost.api.recordedAudioUrl.value).toBe('blob:audio-1')

    stoppedHost.wrapper.unmount()
    expect(env.revokeObjectURL).toHaveBeenCalledWith('blob:audio-1')
  })
})
