/**
 * The Plex tab: the pane of the kind a plugin registered, drawn on the note last opened.
 */
import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import type { AnyTabKind } from '@numen/plugin-loader'
import PlexPage from './PlexPage.vue'

const PlexPane = defineComponent({
  props: { state: { type: Object, required: true } },
  setup: (props) => () => h('p', { 'data-focus': (props.state as { path: string }).path }),
})

const PLEX_KIND: AnyTabKind = {
  kind: 'plex',
  pane: PlexPane,
  open: (path) => ({ path }),
}

describe('PlexPage', () => {
  it('draws the pane of the kind on the note last opened', () => {
    const page = mount(PlexPage, { props: { kind: PLEX_KIND, path: 'Cooking.md' } })

    const plex = page.get('[data-testid="plex"]')
    expect(plex.get('[data-focus]').attributes('data-focus')).toBe('Cooking.md')
    expect(page.find('[data-testid="plex-empty"]').exists()).toBe(false)
  })

  it('says so while no plugin draws a plex', () => {
    const page = mount(PlexPage, { props: { kind: null, path: 'Cooking.md' } })

    expect(page.find('[data-focus]').exists()).toBe(false)
    expect(page.get('[data-testid="plex-empty"]').text()).not.toBe('')
  })
})
