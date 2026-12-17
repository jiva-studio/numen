import { describe, expect, it, vi } from 'vitest'
import { mockVaultState } from '@/testing/answers'
import { getTabs, mountWindow } from '@/testing/window'

describe('restoring a session with a disabled plugin', () => {
  it('restores a session holding a tab of a disabled plugin without throwing', async () => {
    try {
      mockVaultState.detachedTab = {
        id: 'disabled-plugin:/docs/sample.pdf',
        kind: 'disabled-plugin',
        path: '/docs/sample.pdf',
        title: 'sample.pdf',
        state: '',
      }
      vi.stubGlobal(
        'location',
        new URL('http://localhost/?window=secondary&id=disabled-plugin:/docs/sample.pdf'),
      )

      const window = await mountWindow()
      expect(getTabs(window)).toEqual([
        { id: 'disabled-plugin:/docs/sample.pdf', title: 'sample.pdf' },
      ])
      expect(window.text()).toContain('Plugin unavailable')
      expect(window.text()).toContain('The plugin for this tab is disabled or missing.')
    } finally {
      vi.unstubAllGlobals()
    }
  })
})
