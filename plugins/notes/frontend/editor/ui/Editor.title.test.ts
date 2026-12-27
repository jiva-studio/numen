/** Whether the title of the text is in view, as the editor tells the page around it. */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { EditorView } from '@codemirror/view'
import { forceParsing } from '@codemirror/language'
import Editor from './Editor.vue'

const mounted: { unmount: () => void }[] = []

const waitForMeasure = (view: EditorView) => {
  forceParsing(view, view.state.doc.length, 5000)
  return new Promise<void>((resolve) => view.requestMeasure({ read: () => resolve() }))
}

async function openText(modelValue: string) {
  const wrapper = mount(Editor, { attachTo: document.body, props: { modelValue } })
  mounted.push(wrapper)
  const view = EditorView.findFromDOM(wrapper.element as HTMLElement)
  if (!view) throw new Error('the editor drew no view')
  await waitForMeasure(view)

  const scrollTo = async (top: number) => {
    view.scrollDOM.scrollTop = top
    view.scrollDOM.dispatchEvent(new Event('scroll'))
    await waitForMeasure(view)
  }
  return { view, scrollTo, getReports: () => wrapper.emitted('title-in-view') }
}

afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  document.body.innerHTML = ''
})

describe('the title of the text', () => {
  it('is reported once when it is scrolled out of view, and once when it is in view again', async () => {
    const { scrollTo, getReports } = await openText('# Milk\n\nTwo bottles')
    expect(getReports()).toEqual([[true]])

    await scrollTo(500)
    await scrollTo(600)
    expect(getReports()).toEqual([[true], [false]])

    await scrollTo(0)
    expect(getReports()).toEqual([[true], [false], [true]])
  })

  it.each([
    ['holds no heading', 'Two bottles'],
    ['starts with a heading of a lower level', '## Milk'],
    ['has its heading below other text', 'Two bottles\n\n# Milk'],
    ['is empty', ''],
  ])('is not in view in a text that %s', async (_name, text) => {
    expect((await openText(text)).getReports()).toEqual([[false]])
  })

  it('is reported in view after it is typed', async () => {
    const { view, getReports } = await openText('Milk')

    view.dispatch({ changes: { from: 0, insert: '# ' } })
    await waitForMeasure(view)

    expect(getReports()).toEqual([[false], [true]])
  })
})
