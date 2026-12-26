/** The plugin whose sample the preview of the plex settings draws. */
import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { createPluginStyles, type AnyTabKind } from '@numen/plugin-host'
import PlexPreview from './PlexPreview.vue'

const createKind = (kind: string): AnyTabKind => ({
  kind,
  pluginId: `org.example.${kind}`,
  pane: defineComponent({ setup: () => () => h('div') }),
  open: (path) => ({ path }),
  display: { placement: { pane: 'main', order: 0 } },
})

const createSample = (pluginId: string) =>
  new Map([
    [
      'sample',
      { component: defineComponent({ setup: () => () => h('p', `sample of ${pluginId}`) }) },
    ],
  ])

const mountPreview = (kinds: readonly AnyTabKind[]) =>
  mount(PlexPreview, {
    props: {
      kinds,
      styles: createPluginStyles(),
      getSettingsViews: createSample as never,
      failure: 'the graph is broken',
    },
  })

describe('PlexPreview', () => {
  it('draws the sample of the plex when the kind of a note is registered before it', () => {
    const preview = mountPreview([createKind('note'), createKind('plex')])

    expect(preview.text()).toBe('sample of org.example.plex')
  })

  it('says why there is no plex while the only kind is the one that draws a note', () => {
    const preview = mountPreview([createKind('note')])

    expect(preview.get('[data-testid="plex-empty"]').text()).toContain('the graph is broken')
  })
})
