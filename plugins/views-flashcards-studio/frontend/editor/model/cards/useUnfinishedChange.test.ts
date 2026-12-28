// @vitest-environment jsdom
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { defineComponent, h, toHandlers } from 'vue'
import { useUnfinishedChange } from './useUnfinishedChange'

const mountEditor = () => {
  let isChanging = false
  const Editor = defineComponent(() => {
    const listeners = useUnfinishedChange((next) => {
      isChanging = next
    })
    return () =>
      h('div', toHandlers(listeners), [
        h('input'),
        h('textarea'),
        h('p', { onDrop: (event: Event) => event.stopPropagation() }),
      ])
  })
  return { editor: mount(Editor), getIsChanging: () => isChanging }
}

describe('a change the person is in the middle of', () => {
  it.each([
    ['a composed word', 'textarea', 'compositionstart', 'compositionend'],
    ['a composed word whose box is left', 'textarea', 'compositionstart', 'focusout'],
    ['a dragged item', 'p', 'dragstart', 'dragend'],
    ['an item dropped on a part that keeps the drop to itself', 'p', 'dragstart', 'drop'],
    ['a typed name', 'input', 'input', 'focusout'],
    ['a name entered with a key', 'input', 'input', 'keydown:Enter'],
    ['a name given up', 'input', 'input', 'keydown:Escape'],
  ])('is %s', async (_name, box, begins, ends) => {
    const { editor, getIsChanging } = mountEditor()

    await editor.get(box).trigger(begins)
    expect(getIsChanging()).toBe(true)

    const [event = '', key] = ends.split(':')
    await editor.get(box).trigger(event, key === undefined ? {} : { key })
    expect(getIsChanging()).toBe(false)
  })

  it('is no value typed into a text, nor another key in a name', async () => {
    const { editor, getIsChanging } = mountEditor()

    await editor.get('textarea').trigger('input')
    expect(getIsChanging()).toBe(false)

    await editor.get('input').trigger('input')
    await editor.get('input').trigger('keydown', { key: 'a' })
    expect(getIsChanging()).toBe(true)
  })

  it('goes on while another one is not finished', async () => {
    const { editor, getIsChanging } = mountEditor()
    await editor.get('input').trigger('input')
    await editor.get('input').trigger('compositionstart')

    await editor.get('input').trigger('compositionend')

    expect(getIsChanging()).toBe(true)
  })

  it('ends with the editor', async () => {
    const { editor, getIsChanging } = mountEditor()
    await editor.get('p').trigger('dragstart')

    editor.unmount()

    expect(getIsChanging()).toBe(false)
  })
})
