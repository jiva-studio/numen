import { computed, shallowRef, type Ref } from 'vue'
import { Facet } from '@codemirror/state'
import type { NoteText } from '@numen/plugin-sdk'
import { editSection, readSection, type SectionView } from '../lib/section'
import { t } from '../../lib/t'

export const ancestors = Facet.define<readonly string[], readonly string[]>({
  combine: (values) => values[0] ?? [],
})

export function createProjectedNote(
  note: NoteText,
  title: string,
  chain: readonly string[],
  isReadOnly: Readonly<Ref<boolean>>,
): NoteText {
  const local = shallowRef<SectionView>()
  const section = computed<SectionView | undefined>((previous) => {
    const source = note.body.value
    if (!title) return { source, body: source, from: 0, to: source.length }
    if (local.value?.source === source) return local.value
    if (previous?.source === source) return previous
    return readSection(source, title, local.value ?? previous)
  })
  const body = computed<string>(
    (previous) => section.value?.body ?? local.value?.body ?? previous ?? '',
  )
  const isBlocked = computed(
    () => isReadOnly.value || note.isReadOnly?.value === true || !section.value,
  )
  const errorMessage = computed(() => {
    if (note.errorMessage.value || note.isLoading.value || section.value)
      return note.errorMessage.value
    return `${t('embed.sectionMissing')} — ${title}`
  })
  return {
    isLoading: note.isLoading,
    save: () => note.save(),
    extensions: ancestors.of(chain),
    body,
    errorMessage,
    canRetry: computed(() => Boolean(note.errorMessage.value)),
    isReadOnly: isBlocked,
    updateBody(value, observed) {
      const current = section.value
      if (!current || isBlocked.value) return false
      if (observed !== undefined && current.body !== observed) return false
      if (!title) return note.updateBody(value, current.source)
      const next = editSection(current, value)
      local.value = next
      if (next.source === current.source) return
      const result = note.updateBody(next.source, current.source)
      if (result === false || note.body.value !== next.source) {
        local.value = current
        return false
      }
    },
  }
}
