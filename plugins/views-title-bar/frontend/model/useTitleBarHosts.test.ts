import { describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { useTitleBarHosts } from './useTitleBarHosts'

describe('useTitleBarHosts', () => {
  it('starts with empty lists and default state when optional hosts are absent and slots have not emitted', () => {
    const disposeCommands = vi.fn()
    const disposeStatus = vi.fn()
    const host = {
      slots: {
        watchEntries: vi
          .fn()
          .mockReturnValueOnce({ dispose: disposeCommands })
          .mockReturnValueOnce({ dispose: disposeStatus }),
      },
    }

    const scope = effectScope()
    const state = scope.run(() => useTitleBarHosts(host))!

    expect(state.commands.value).toStrictEqual([])
    expect(state.status.value).toStrictEqual([])
    expect(state.commandIds.value).toStrictEqual([])
    expect(state.vaults.value).toStrictEqual({ vaults: [], current: null })
    expect(state.window.value).toStrictEqual({ isMaximized: false, isFullscreen: false })

    scope.stop()
    expect(disposeCommands).toHaveBeenCalledTimes(1)
    expect(disposeStatus).toHaveBeenCalledTimes(1)
  })
})
