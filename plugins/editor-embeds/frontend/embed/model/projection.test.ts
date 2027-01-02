import { ref } from 'vue'
import type { NoteTabState } from '@numen/plugin-sdk'
import { describe, expect, it } from 'vitest'
import { createProjectedNote } from './projection'

function createNote(text: string) {
  const body = ref(text)
  const state: NoteTabState = {
    path: 'Lake.md',
    body,
    isLoading: ref(false),
    errorMessage: ref(''),
    updateBody: (text) => {
      body.value = text
    },
    save: () => undefined,
  }
  return { state, body }
}

describe('an embedded note', () => {
  it.each(['- Пункт', '### Подзаголовок'])('keeps each keystroke and undo for %s', (text) => {
    const source = '### Ветер\n### Дождь\nНет'
    const { state, body } = createNote(source)
    const part = createProjectedNote(state, 'Ветер', ['Survey.md'], ref(false))
    for (let i = 1; i <= text.length; i++) {
      const typed = text.slice(0, i)
      part.updateBody(typed, text.slice(0, i - 1))
      expect(part.body.value).toBe(typed)
      expect(body.value).toBe(`### Ветер\n${typed}\n### Дождь\nНет`)
    }
    part.updateBody('', text)
    expect(part.body.value).toBe('')
    expect(body.value).toBe(source)
  })

  it('keeps a typed heading while a second projection edits the next section', () => {
    const { state, body } = createNote('## Wind\n## Rain\nNone')
    const wind = createProjectedNote(state, 'Wind', ['Survey.md'], ref(false))
    const rain = createProjectedNote(state, 'Rain', ['Survey.md'], ref(false))
    wind.updateBody('#', '')
    rain.updateBody('Clouds', 'None')
    expect(wind.body.value).toBe('#')
    wind.updateBody('### Noon', '#')
    expect(body.value).toBe('## Wind\n### Noon\n## Rain\nClouds')
    expect(rain.body.value).toBe('Clouds')
  })

  it('preserves a draft when the original moves it and stops editing if its heading disappears', () => {
    const { state, body } = createNote('## Wind\n## Rain\nNone')
    const part = createProjectedNote(state, 'Wind', ['Survey.md'], ref(false))
    part.updateBody('#', '')
    state.updateBody('Forecast\n\n' + body.value)
    expect(part.body.value).toBe('#')
    part.updateBody('## Storm', '#')
    expect(body.value).toBe('Forecast\n\n## Wind\n## Storm\n## Rain\nNone')
    state.updateBody('## Rain\nNone')
    expect(part.isReadOnly?.value).toBe(true)
    expect(part.body.value).toBe('## Storm')
    expect(part.errorMessage.value).toContain('Wind')
    part.updateBody('Cold', '## Storm')
    expect(body.value).toBe('## Rain\nNone')
    state.updateBody('## Wind\nWarm')
    expect(part.isReadOnly?.value).toBe(false)
    expect(part.body.value).toBe('Warm')
    expect(part.errorMessage.value).toBe('')
  })

  it('keeps a separator in the file when the last newline is removed in the editor', () => {
    const { state, body } = createNote('## Wind\nCold\n## Rain\nNone')
    const part = createProjectedNote(state, 'Wind', ['Survey.md'], ref(false))
    part.updateBody('Cold', 'Cold\n')
    expect(part.body.value).toBe('Cold')
    part.updateBody('Colder', 'Cold')
    expect(body.value).toBe('## Wind\nColder\n## Rain\nNone')
  })

  it('keeps simultaneous edits to the same section from replacing a newer draft', () => {
    const { state, body } = createNote('## Wind\nCalm')
    const first = createProjectedNote(state, 'Wind', ['Survey.md'], ref(false))
    const second = createProjectedNote(state, 'Wind', ['Other.md'], ref(false))
    const before = second.body.value
    first.updateBody('Cold', before)
    expect(second.updateBody('Dry', before)).toBe(false)
    expect(second.body.value).toBe('Cold')
    expect(body.value).toBe('## Wind\nCold')
  })

  it('reports a rejected write and keeps the last accepted section', () => {
    const { state, body } = createNote('## Wind\nCalm')
    const part = createProjectedNote(state, 'Wind', ['Survey.md'], ref(false))
    expect(part.updateBody('Cold', 'Calm')).toBeUndefined()
    state.updateBody = () => false
    expect(part.updateBody('Dry', 'Cold')).toBe(false)
    expect(part.body.value).toBe('Cold')
    expect(body.value).toBe('## Wind\nCold')
  })

  it('keeps a newer edit when a previous version arrives late', () => {
    const { state, body } = createNote('## Wind\nCalm')
    const part = createProjectedNote(state, 'Wind', ['Survey.md'], ref(false))
    const before = part.body.value
    state.updateBody('## Wind\nCold')
    part.updateBody('Dry', before)
    expect(body.value).toBe('## Wind\nCold')
  })

  it('changes the current section in both views after another edit shifts it', () => {
    const { state, body } = createNote('## Wind\nCalm\n## Rain\nNone')
    const full = createProjectedNote(state, '', ['Survey.md'], ref(false))
    const part = createProjectedNote(state, 'Wind', ['Survey.md'], ref(false))
    full.updateBody('New introduction\n\n' + body.value)
    part.updateBody('Warm')
    expect(full.body.value).toBe('New introduction\n\n## Wind\nWarm\n## Rain\nNone')
  })

  it('keeps the target read only while the outer editor is read only', () => {
    const { state, body } = createNote('Weather')
    const readOnly = ref(true)
    const view = createProjectedNote(state, '', ['Survey.md'], readOnly)
    view.updateBody('Edited')
    expect(body.value).toBe('Weather')
    readOnly.value = false
    view.updateBody('Edited')
    expect(body.value).toBe('Edited')
  })
})
