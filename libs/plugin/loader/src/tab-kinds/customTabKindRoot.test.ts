/**
 * The shadow host of a plugin pane carries the scroll bars the window draws, as the root of the
 * page does, so the rules gated on the root reach the pane through `:host()`.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { createPluginStyles } from '../styles'
import { createCustomTabKind, pickCustomTabParts } from './customTabKind'
import { createTestHostDeps } from '../testing/hostDeps'

const MARK = 'data-scroll-bars'

const LogList = defineComponent({
  setup: () => () => h('ul', [h('li', 'Indexed 412 notes in Lectures')]),
})

const pane = createCustomTabKind(
  'tools-logs',
  pickCustomTabParts({ kind: 'logs', component: LogList }),
  {
    ...createTestHostDeps({ target: 'desktop.editor', registerKind: () => () => undefined }),
    styles: createPluginStyles(),
  },
).pane

let wrapper: VueWrapper | undefined

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.documentElement.removeAttribute(MARK)
  document.body.replaceChildren()
})

const openPane = async (): Promise<HTMLElement> => {
  wrapper = mount(pane, { props: { state: { path: '' } }, attachTo: document.body })
  await nextTick()
  const host = document.querySelector<HTMLElement>('[data-plugin-id]')
  if (!host?.shadowRoot) throw new Error('the pane drew no shadow host')
  return host
}

const markRoot = async (value: string | null) => {
  if (value === null) document.documentElement.removeAttribute(MARK)
  else document.documentElement.setAttribute(MARK, value)
  await Promise.resolve()
}

describe('the shadow host of a plugin pane', () => {
  it('carries the scroll bars the root names when the pane opens', async () => {
    await markRoot('numen')

    expect((await openPane()).getAttribute(MARK)).toBe('numen')
  })

  it('follows the root when the scroll bars change after the pane opened', async () => {
    const host = await openPane()
    expect(host.hasAttribute(MARK)).toBe(false)

    await markRoot('numen')
    expect(host.getAttribute(MARK)).toBe('numen')

    await markRoot('system')
    expect(host.getAttribute(MARK)).toBe('system')

    await markRoot(null)
    expect(host.hasAttribute(MARK)).toBe(false)
  })

  it('stops following the root once the pane is closed', async () => {
    const host = await openPane()
    wrapper?.unmount()
    wrapper = undefined

    await markRoot('numen')

    expect(host.hasAttribute(MARK)).toBe(false)
  })
})
