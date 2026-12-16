/**
 * The scroll bars of a list in a plugin pane, drawn in a browser that draws scroll bars: thin where
 * the window draws its own, the system's where it keeps them. The pane's shadow root takes the
 * window's sheets, and `:root` matches nothing in it, so the host carries the mark of the root.
 */
import '@numen/ui/styles.css'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { createPluginPanes } from '@/testing/pluginPanes'

const { createPluginContext, openTab, closeTabs } = createPluginPanes()

const LOG_LINES = Array.from(
  { length: 40 },
  (_, line) => `Indexed note ${line + 1} of the Lectures vault`,
)

createPluginContext('tools-logs').register.addTabKind({
  kind: 'logs',
  title: 'Logs',
  component: defineComponent({
    setup: () => () =>
      h(
        'ul',
        { class: 'log-lines', style: { height: '80px', overflow: 'auto', margin: 0 } },
        LOG_LINES.map((line) => h('li', line)),
      ),
  }),
})

const MARK = 'data-scroll-bars'

/** The width of the thin scroll bar the page draws, `--numen-scrollbar-size`. */
const THIN = 10

const markRoot = async (value: string) => {
  document.documentElement.setAttribute(MARK, value)
  await nextTick()
}

const measureScrollBar = (pane: HTMLElement): number => {
  const list = pane.querySelector('[data-plugin-id]')?.shadowRoot?.querySelector('.log-lines')
  if (!(list instanceof HTMLElement)) throw new Error('the pane drew no log list')
  return list.offsetWidth - list.clientWidth
}

afterEach(() => {
  closeTabs()
  document.documentElement.removeAttribute(MARK)
})

describe('the scroll bars of a plugin pane', () => {
  it('are thin where the window draws its own', async () => {
    await markRoot('numen')

    expect(measureScrollBar(await openTab('logs', 'Logs'))).toBe(THIN)
  })

  it('are the system ones where the window keeps them', async () => {
    await markRoot('system')

    expect(measureScrollBar(await openTab('logs', 'Logs'))).not.toBe(THIN)
  })

  it('turn thin when the window takes its own after the pane opened', async () => {
    await markRoot('system')
    const pane = await openTab('logs', 'Logs')

    await markRoot('numen')

    expect(measureScrollBar(pane)).toBe(THIN)
  })
})
