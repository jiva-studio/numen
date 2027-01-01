import { ref, shallowRef, watch } from 'vue'
import type { ChatTarget } from '../types'
import type { useAgentHistory } from './useAgentHistory'

export interface SearchPosition {
  readonly query: string
  readonly target: ChatTarget
  readonly scrollTop: number
}

export function useHistoryReturn(history: ReturnType<typeof useAgentHistory> | undefined) {
  const isSearching = ref(false)
  const position = shallowRef<SearchPosition>()
  const revision = ref(0)
  let selected: SearchPosition | undefined

  function restore() {
    if (!selected) return
    position.value = selected
    selected = undefined
    isSearching.value = true
    revision.value++
  }

  function onSelect(next: SearchPosition) {
    position.value = undefined
    selected = next.query.trim() ? next : undefined
    if (history?.chatId.value === next.target.chatId) isSearching.value = false
  }

  function onClose() {
    selected = undefined
    position.value = undefined
    isSearching.value = false
  }

  function onReturn(event: KeyboardEvent) {
    if (!selected || isSearching.value || event.defaultPrevented) return
    if (
      event.target instanceof Element &&
      event.target.closest('input, textarea, [contenteditable="true"]')
    )
      return
    event.preventDefault()
    event.stopPropagation()
    restore()
  }

  if (history) {
    watch(history.session.shown, () => {
      if (isSearching.value) restore()
    })
  }

  return { isSearching, position, revision, onSelect, onClose, onReturn }
}
