import { describe, expect, it } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import type { AnyTabKind } from '@/entities/tab'
import { createTestTabs } from '@/testing/tabs'
import TabPane from './TabPane.vue'

describe('the pane of a reader tab opened again on another file', () => {
  it('is drawn anew under its pane key, as a reader reads its file once as it is set up', async () => {
    const setUp: string[] = []
    const ReaderPane = defineComponent({
      props: { state: { type: Object, required: true } },
      setup(props) {
        const path = (props.state as { path: string }).path
        setUp.push(path)
        return () => h('p', path)
      },
    })
    const reader: AnyTabKind = {
      kind: 'reader:pdf',
      open: (path: string) => ({ path }),
      pane: ReaderPane,
      address: { canShow: (path: string) => path.endsWith('.pdf') },
    }
    const windowTabs = createTestTabs()
    windowTabs.kinds.registerKinds([reader])
    const id = await windowTabs.tabs.openTabOfKind('reader:pdf', 'Library/Tide Tables.pdf')
    const wrapper = mount(
      defineComponent({
        render: () =>
          h(TabPane, { key: windowTabs.getPaneKey(id), tab: windowTabs.tabs.getTab(id) }),
      }),
    )

    await windowTabs.tabs.reopenTab(id, 'Library/Field Guide.pdf')
    await nextTick()

    expect(wrapper.text()).toBe('Library/Field Guide.pdf')
    expect(setUp).toStrictEqual(['Library/Tide Tables.pdf', 'Library/Field Guide.pdf'])
  })
})
