/** What the Plex tab says of its plugins: why there is no plex, and which of their failures it passes on. */
import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { createPluginStyles, type AnyTabKind, type VaultChangeEvent } from '@numen/plugin-host'
import PlexTab from './PlexTab.vue'

const PLEX_KIND: AnyTabKind = {
  kind: 'plex',
  pane: defineComponent({ setup: () => () => h('div') }),
  open: (path) => ({ path }),
}

const FAILURE = { title: 'Action failed', reason: 'Soup could not be linked' }

const mountTab = (kinds: readonly AnyTabKind[]) =>
  mount(PlexTab, {
    props: {
      kinds,
      styles: createPluginStyles(),
      path: 'Cooking.md',
      watch: () => new ReadableStream<VaultChangeEvent>(),
      pluginFailure: FAILURE,
      failure: 'the graph is broken',
    },
  })

describe('PlexTab', () => {
  it('says once why there is no plex', () => {
    const tab = mountTab([])

    expect(tab.get('[data-testid="plex-empty"]').text()).toContain('the graph is broken')
    expect(tab.emitted('plugin-failed')).toBeUndefined()
  })

  it('emits each failure of a plugin once the plex is drawn', async () => {
    const tab = mountTab([])
    await tab.setProps({ kinds: [PLEX_KIND] })
    await tab.setProps({ pluginFailure: { ...FAILURE } })

    expect(tab.emitted('plugin-failed')).toStrictEqual([[FAILURE], [FAILURE]])
    expect(tab.find('[data-testid="plex-empty"]').exists()).toBe(false)
  })
})
