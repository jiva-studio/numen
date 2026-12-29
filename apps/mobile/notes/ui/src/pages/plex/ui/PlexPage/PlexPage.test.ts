/**
 * The Plex tab: the pane of the kind a plugin registered, drawn on the note last opened.
 */
import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import type { AnyTabKind } from '@numen/plugin-host'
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

  it('shows only that it is loading while the plugins are loading', () => {
    const page = mount(PlexPage, { props: { kind: null, path: 'Cooking.md', isLoading: true } })

    expect(page.get('[data-testid="plex-loading"]').attributes('role')).toBe('status')
    expect(page.find('[data-testid="plex-empty"]').exists()).toBe(false)
    expect(page.text()).toBe('Loading…')
  })

  it('shows that it is loading until the note to open on is known', async () => {
    const page = mount(PlexPage, { props: { kind: PLEX_KIND, path: null } })
    expect(page.find('[data-testid="plex-loading"]').exists()).toBe(true)

    await page.setProps({ path: 'Cooking.md' })

    expect(page.find('[data-testid="plex-loading"]').exists()).toBe(false)
    expect(page.find('[data-focus]').exists()).toBe(true)
  })

  it('says that there is no plex, and why, once the loading ended without one', () => {
    const page = mount(PlexPage, {
      props: { kind: null, path: 'Cooking.md', failure: 'The plugin did not start within 30 s' },
    })

    expect(page.find('[data-testid="plex-loading"]').exists()).toBe(false)
    expect(page.get('[data-testid="plex-empty"]').text()).toContain('The plex is not loaded')
    expect(page.get('[data-testid="plex-empty"]').text()).toContain(
      'The plugin did not start within 30 s',
    )
  })

  it('draws the plex once it is there, though other plugins are still loading', () => {
    const page = mount(PlexPage, {
      props: { kind: PLEX_KIND, path: 'Cooking.md', isLoading: true },
    })

    expect(page.find('[data-focus]').exists()).toBe(true)
    expect(page.find('[data-testid="plex-loading"]').exists()).toBe(false)
  })
})
