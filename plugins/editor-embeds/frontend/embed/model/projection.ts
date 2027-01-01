import { computed, type Ref } from 'vue'
import { Facet } from '@codemirror/state'
import type { NoteTabState } from '@numen/plugin-sdk'
import { findSection, replaceSection } from '../lib/section'
import { t } from '../../lib/t'

export const ancestors = Facet.define<readonly string[], readonly string[]>({
  combine: (values) => values[0] ?? [],
})

export function createProjectedNote(
  note: NoteTabState,
  title: string,
  chain: readonly string[],
  isReadOnly: Readonly<Ref<boolean>>,
): NoteTabState {
  const section = computed(() => {
    const source = note.body.value
    if (!title) return { from: 0, to: source.length }
    return findSection(source, title)
  })
  const body = computed(() => {
    const range = section.value
    return range ? note.body.value.slice(range.from, range.to) : ''
  })
  const errorMessage = computed(() => {
    if (note.errorMessage.value || note.isLoading.value || section.value)
      return note.errorMessage.value
    return `${t('embed.sectionMissing')} — ${title}`
  })
  return {
    ...note,
    get path() {
      return note.path
    },
    extensions: ancestors.of(chain),
    body,
    errorMessage,
    isReadOnly: computed(
      () => isReadOnly.value || note.isReadOnly?.value === true || !section.value,
    ),
    updateBody(value, observed) {
      const range = section.value
      if (!range || isReadOnly.value || note.isReadOnly?.value) return
      if (observed !== undefined && body.value !== observed) return
      const source = note.body.value
      note.updateBody(title ? replaceSection(source, range, value) : value, source)
    },
  }
}
