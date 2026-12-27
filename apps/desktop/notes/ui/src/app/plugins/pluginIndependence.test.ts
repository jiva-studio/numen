import { describe, expect, it } from 'vitest'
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
      window.history.replaceState(
        null,
        '',
        '/?window=secondary&id=disabled-plugin:/docs/sample.pdf',
      )

      const wrapper = await mountWindow()
      expect(getTabs(wrapper)).toEqual([
        { id: 'disabled-plugin:/docs/sample.pdf', title: 'sample.pdf' },
      ])
      expect(wrapper.text()).toContain('Plugin unavailable')
      expect(wrapper.text()).toContain('The plugin for this tab is disabled or missing.')
    } finally {
      window.history.replaceState(null, '', '/')
    }
  })
})
