/** What the Plex tab says of its plugins: why there is no plex, and their errors over the plex. */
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

const mountTab = (kinds: readonly AnyTabKind[]) =>
  mount(PlexTab, {
    props: {
      kinds,
      styles: createPluginStyles(),
      path: 'Cooking.md',
      watch: () => new ReadableStream<VaultChangeEvent>(),
      errorMessage: 'Soup could not be linked',
      failure: 'the graph is broken',
    },
  })

describe('PlexTab', () => {
  it('says once why there is no plex', () => {
    const tab = mountTab([])

    expect(tab.get('[data-testid="plex-empty"]').text()).toContain('The graph is broken')
    expect(tab.find('[role="alert"]').exists()).toBe(false)
  })

  it('shows the error of a plugin over the plex', () => {
    const tab = mountTab([PLEX_KIND])

    expect(tab.get('[role="alert"]').text()).toBe('Soup could not be linked')
    expect(tab.find('[data-testid="plex-empty"]').exists()).toBe(false)
  })
})
