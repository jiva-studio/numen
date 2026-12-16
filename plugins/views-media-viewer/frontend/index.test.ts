import { describe, expect, it, vi } from 'vitest'
import { AudioLines } from '@lucide/vue'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import plugin, { activate, MEDIA, MediaRecordingTab, RECORDER } from './index'
import { createRecordings } from './api/wire'

describe('media-viewer plugin', () => {
  it('registers audio reader and recording tab kind upon activation', () => {
    const context = createMockPluginContext({ pluginId: 'md.numen.views.media.viewer' })
    const services = createMockHostServices()
    const registerReaderSpy = vi.spyOn(context.register, 'addReader')
    const registerTabKindSpy = vi.spyOn(context.register, 'addTabKind')

    activate(context, services)

    expect(registerReaderSpy).toHaveBeenCalledWith({
      id: 'media-viewer',
      component: expect.anything(),
      title: 'Audio Player',
      icon: AudioLines,
      capabilities: ['recording', 'media', 'audio'],
    })

    expect(registerTabKindSpy).toHaveBeenCalledWith({
      kind: 'recording',
      open: expect.any(Function),
      component: MediaRecordingTab,
      title: 'Record Audio',
    })
  })

  it('registers the tab kind a note with media opens in, titled by the note', () => {
    const context = createMockPluginContext({ pluginId: 'md.numen.views.media.viewer' })
    const services = createMockHostServices()

    activate(context, services)

    const kind = context.getRegisteredTabKinds().find((one) => one.kind === MEDIA)
    expect(MEDIA).toBe('media')
    expect(kind?.component).toBeDefined()
    const state = kind?.open?.('links/Tidal mills.md', 'tab')
    expect(kind?.getTitle?.(state as never)).toBe('Tidal mills')
    expect(kind?.getTarget?.(state as never)).toStrictEqual({
      path: 'links/Tidal mills.md',
      file: 'links/Tidal mills.md',
      title: 'Tidal mills',
    })
  })

  it('follows a linked tab to a note and to no other file', () => {
    const context = createMockPluginContext({ pluginId: 'md.numen.views.media.viewer' })
    activate(context, createMockHostServices())

    const kind = context.getRegisteredTabKinds().find((one) => one.kind === MEDIA)

    expect(kind?.accepts?.('links/Tidal mills.md')).toBe(true)
    expect(kind?.accepts?.('Library/Field Guide.pdf')).toBe(false)
  })

  it('moves a media tab to the renamed path and keeps its title in step', async () => {
    const context = createMockPluginContext({ pluginId: 'md.numen.views.media.viewer' })
    activate(context, createMockHostServices())

    const kind = context.getRegisteredTabKinds().find((one) => one.kind === MEDIA)
    const state = kind?.open?.('links/Tidal mills.mp3', 'tab')
    await kind?.navigate?.(state as never, 'links/Tides.mp3', '')

    expect(kind?.getTitle?.(state as never)).toBe('Tides')
    expect(kind?.getOpenTab?.(state as never)).toStrictEqual({ path: 'links/Tides.mp3' })
  })

  it('opens a tab to record in from its command', async () => {
    const kinds: (string | undefined)[] = []
    const context = createMockPluginContext({ pluginId: 'md.numen.views.media.viewer' })
    const services = createMockHostServices({
      openTab: (kind) => {
        kinds.push(kind)
        return Promise.resolve('')
      },
    })
    activate(context, services)

    expect(context.getRegisteredCommands().map((one) => one.id)).toStrictEqual(['recording.create'])
    await context.triggerCommand('recording.create')

    expect(kinds).toStrictEqual([RECORDER])
  })

  it('declares activate hook on default export', () => {
    expect(plugin).toBeDefined()
    expect(typeof plugin.activate).toBe('function')
  })

  it('watches the work of every plugin on a recording through the task host', () => {
    const tasks = {
      watch: vi.fn(),
      watchAll: vi.fn((onTasks: (list: readonly { about: string }[]) => void) => {
        onTasks([{ about: 'talks/a.mp3' }])
        return { dispose: () => undefined }
      }),
    }
    const { recordings } = createRecordings({ tasks })
    const changes: boolean[] = []

    const stop = recordings.watchWork('talks/a.mp3', (isWorking) => changes.push(isWorking))
    stop()

    expect(tasks.watchAll).toHaveBeenCalledTimes(1)
    expect(tasks.watch).not.toHaveBeenCalled()
    expect(changes).toEqual([true])
  })
})
