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
