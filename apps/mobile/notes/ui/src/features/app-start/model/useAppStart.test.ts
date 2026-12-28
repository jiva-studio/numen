/**
 * How the phone starts its core once the app is shown: what the core answered, the reason it did not start, and the
 * start again of a core the phone unloaded while the app was away.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { Code, ConnectError } from '@connectrpc/connect'
import { setMessageLanguage } from '@numen/result'
import { getLanguage, setLanguage } from '@numen/ui'
import { useAppStart, type CoreWatch } from './useAppStart'

const mounted: { unmount: () => void }[] = []

afterEach(() => {
  for (const wrapper of mounted.splice(0)) wrapper.unmount()
  setVisibility('visible')
  setLanguage('en')
})

const KEPT: CoreWatch<number> = { isGone: async () => false, close: async () => undefined }

function mountStart<T>(start: () => Promise<T>, watch: CoreWatch<T>) {
  let app!: ReturnType<typeof useAppStart<T>>
  const wrapper = mount(
    defineComponent({
      setup() {
        app = useAppStart(start, watch)
        return () => h('div')
      },
    }),
  )
  mounted.push(wrapper)
  return app
}

function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
}

async function showAppAgain(): Promise<void> {
  setVisibility('hidden')
  document.dispatchEvent(new Event('visibilitychange'))
  setVisibility('visible')
  document.dispatchEvent(new Event('visibilitychange'))
  await flushPromises()
}

function createCore() {
  const core = { port: 41234, isUnloaded: false, starts: 0, failures: [] as Error[] }
  const start = async (): Promise<number> => {
    core.starts += 1
    const failure = core.failures.shift()
    if (failure) throw failure
    if (core.isUnloaded) {
      core.isUnloaded = false
      core.port += 1
    }
    return core.port
  }
  const closed: number[] = []
  const watch: CoreWatch<number> = {
    isGone: async (port) => (await start()) !== port,
    close: async (port) => {
      closed.push(port)
    },
  }
  return { core, start, watch, closed }
}

describe('useAppStart', () => {
  it('holds nothing until the core answers, then holds what it answered', async () => {
    let answer: (port: number) => void = () => undefined
    const app = mountStart(
      () =>
        new Promise<number>((resolve) => {
          answer = resolve
        }),
      KEPT,
    )

    expect(app.value.value).toBeNull()
    answer(41234)
    await flushPromises()

    expect(app.value.value).toBe(41234)
    expect(app.errorMessage.value).toBe('')
  })

  it('holds nothing and says why when the core does not start', async () => {
    const app = mountStart(async () => {
      throw new Error('the core stopped')
    }, KEPT)
    await flushPromises()

    expect(app.value.value).toBeNull()
    expect(app.errorMessage.value).toBe('Try again, or close the app and open it again.')
  })

  it('says why in Russian when the core does not start', async () => {
    setMessageLanguage({ getLanguage })
    setLanguage('ru')
    const app = mountStart(async () => {
      throw new Error('the core stopped')
    }, KEPT)
    await flushPromises()

    expect(app.errorMessage.value).toBe(
      'Повторите попытку или закройте приложение и откройте его снова.',
    )
  })

  it('says the text of the code of a failure of the core', async () => {
    const app = mountStart(async () => {
      throw new ConnectError('numen is still starting', Code.Unavailable)
    }, KEPT)
    await flushPromises()

    expect(app.errorMessage.value).toBe('Numen is busy; try again')
  })

  it('keeps the started value when the app is shown again and the core has not moved', async () => {
    const { core, start, watch, closed } = createCore()
    const app = mountStart(start, watch)
    await flushPromises()

    await showAppAgain()

    expect(app.value.value).toBe(41234)
    expect(core.starts).toBe(2)
    expect(closed).toEqual([])
  })

  it('starts over the core the phone unloaded while the app was away, and says nothing', async () => {
    const { core, start, watch, closed } = createCore()
    const app = mountStart(start, watch)
    await flushPromises()

    core.isUnloaded = true
    await showAppAgain()

    expect(app.value.value).toBe(41235)
    expect(app.errorMessage.value).toBe('')
    expect(closed).toEqual([41234])
  })

  it('says why once the core cannot be started again, and holds the app again after Try again', async () => {
    const { core, start, watch } = createCore()
    const app = mountStart(start, watch)
    await flushPromises()

    core.isUnloaded = true
    core.failures.push(new Error('the vault folder is gone'))
    await showAppAgain()

    expect(app.value.value).toBeNull()
    expect(app.errorMessage.value).not.toBe('')

    await app.retry()

    expect(app.value.value).toBe(41235)
    expect(app.errorMessage.value).toBe('')
  })

  it('asks nothing while the app has no core to look for', async () => {
    const { core, start, watch } = createCore()
    core.failures.push(new Error('the vault folder is gone'))
    mountStart(start, watch)
    await flushPromises()

    await showAppAgain()

    expect(core.starts).toBe(1)
  })
})
