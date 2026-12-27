/** Whether the title of the text is in view, as the editor tells the page around it. */
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { EditorView } from '@codemirror/view'
import Editor from './Editor.vue'

const mounted: { unmount: () => void }[] = []

const waitForMeasure = () => new Promise((resolve) => setTimeout(resolve, 50))

async function openText(modelValue: string) {
  const wrapper = mount(Editor, { attachTo: document.body, props: { modelValue } })
  mounted.push(wrapper)
  const view = EditorView.findFromDOM(wrapper.element as HTMLElement)
  if (!view) throw new Error('the editor drew no view')
  await waitForMeasure()

  const scrollTo = async (top: number) => {
    view.scrollDOM.scrollTop = top
    view.scrollDOM.dispatchEvent(new Event('scroll'))
    await waitForMeasure()
  }
  return { view, scrollTo, getReports: () => wrapper.emitted('title-in-view') }
}

afterEach(() => {
  while (mounted.length) mounted.pop()?.unmount()
  document.body.innerHTML = ''
})

describe('the title of the text', () => {
  it('leaves the view when it is scrolled away, and comes back', async () => {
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

  it('comes into view once it is typed', async () => {
    const { view, getReports } = await openText('Milk')

    view.dispatch({ changes: { from: 0, insert: '# ' } })
    await waitForMeasure()

    expect(getReports()).toEqual([[false], [true]])
  })
})
