/** When the lists of commands the plugins declare are read again. */
import { describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import { watchCommandLists } from './watchCommandLists'
import { createEmitter } from '@/shared/api/emitter'
import type { SettingEdit } from '@/entities/settings'
import type { DeclaredCommands } from './declaredCommands'

const PLEX = 'org.example.plex'

function setup(load = vi.fn(async (): Promise<void> => undefined)) {
  const isOpen = ref(false)
  const writeMessage = vi.fn()
  const plugins = ref([{ id: PLEX, isActive: false }])
  const changes = createEmitter<readonly SettingEdit[]>()
  watchCommandLists(
    {
      commandDeclarations: { load } as unknown as DeclaredCommands,
      writeMessage,
      plugins,
      changes,
    },
    isOpen,
  )
  return { load, plugins, isOpen, writeMessage, announce: changes.emit }
}

describe('the lists of declared commands', () => {
  it('are read as the window starts', () => {
    expect(setup().load).toHaveBeenCalledTimes(1)
  })

  it('are read again when the core announces that a plugin is on or off, and after the stream was lost', () => {
    const { load, announce } = setup()

    announce([{ at: [PLEX, 'enabled'], value: 'false' }])
    expect(load).toHaveBeenCalledTimes(2)

    announce([])
    expect(load).toHaveBeenCalledTimes(3)
  })

  it('are not read again when another setting changes', () => {
    const { load, announce } = setup()

    announce([{ at: [PLEX, 'layout'], value: 'false' }])

    expect(load).toHaveBeenCalledTimes(1)
  })

  it('are read again when a plugin starts', async () => {
    const { load, plugins } = setup()

    plugins.value = [{ id: PLEX, isActive: true }]
    await nextTick()

    expect(load).toHaveBeenCalledTimes(2)
  })

  it('are read each time the palette opens, and not as it closes', async () => {
    const { load, isOpen } = setup()

    isOpen.value = true
    await nextTick()
    expect(load).toHaveBeenCalledTimes(2)

    isOpen.value = false
    await nextTick()
    expect(load).toHaveBeenCalledTimes(2)

    isOpen.value = true
    await nextTick()
    expect(load).toHaveBeenCalledTimes(3)
  })

  it('that cannot be read are written as errors', async () => {
    const { writeMessage, isOpen } = setup(
      vi.fn(async () => {
        throw new Error('the application did not answer')
      }),
    )

    isOpen.value = true
    await vi.waitFor(() => expect(writeMessage).toHaveBeenCalledTimes(2))

    expect(writeMessage.mock.calls.map(([, kind]) => kind)).toStrictEqual(['error', 'error'])
  })
})
