import { computed, ref, shallowRef } from 'vue'
import { reportFailure, runInBackground, useContextMenu, type MenuItem } from '@numen/ui'
import { WORDS } from '../words'
import type { useAgentHistory } from './useAgentHistory'

type History = ReturnType<typeof useAgentHistory>
type Selection = { chatId: string; title: string }

export function useHistoryActions(history: History | undefined) {
  const menu = useContextMenu()
  const selected = shallowRef<Selection>()
  const dialog = ref<'rename' | 'delete'>()
  const title = ref('')
  const error = ref('')
  const isSaving = ref(false)
  const catalogue = history?.catalogue
  const actions = history?.actions
  const items = computed(() =>
    getMenuItems(catalogue?.order.value.sort, selected.value !== undefined),
  )

  function onMenu(event: MouseEvent, chat?: Selection) {
    if (!history) return
    if (
      event.target instanceof Element &&
      event.target.closest('input, textarea, [contenteditable="true"]')
    )
      return
    selected.value = chat
    menu.open(event)
  }

  function onNewChat() {
    if (actions) runInBackground(actions.start(), reportFailure)
  }

  function onChoose(id: string) {
    menu.close()
    if (id === 'new') onNewChat()
    if (catalogue && (id === 'lastMessageAt' || id === 'lastModifiedAt')) {
      runInBackground(catalogue.open({ sort: id, order: 'desc' }), reportFailure)
    }
    if (id === 'rename' || id === 'delete') {
      title.value = selected.value?.title ?? ''
      error.value = ''
      dialog.value = id
    }
  }

  function onCancel() {
    if (!isSaving.value) dialog.value = undefined
  }

  async function onConfirm() {
    const chat = selected.value
    if (!actions || !catalogue || !chat || !dialog.value || isSaving.value) return
    if (dialog.value === 'rename' && !title.value.trim()) return
    isSaving.value = true
    const result =
      dialog.value === 'rename'
        ? await actions.rename(chat.chatId, title.value.trim())
        : await actions.remove(chat.chatId)
    isSaving.value = false
    if (!result.ok) {
      error.value = result.error.message
      return
    }
    dialog.value = undefined
    await catalogue.open()
  }

  return {
    menu,
    items,
    selected,
    onMenu,
    onNewChat,
    onChoose,
    editor: { dialog, title, error, isSaving, onCancel, onConfirm },
  }
}

function getMenuItems(sort: string | undefined, hasSelection: boolean): readonly MenuItem[] {
  return [
    { id: 'new', text: WORDS.newChat },
    ...(hasSelection
      ? [
          { id: 'rename', text: WORDS.rename },
          { id: 'delete', text: WORDS.deleteChat, isDanger: true },
        ]
      : []),
    {
      id: 'sort',
      text: WORDS.sortChats,
      group: 'sort',
      children: [
        {
          id: 'lastMessageAt',
          text: WORDS.lastMessage,
          isDisabled: sort === 'lastMessageAt',
        },
        {
          id: 'lastModifiedAt',
          text: WORDS.lastChange,
          isDisabled: sort === 'lastModifiedAt',
        },
      ],
    },
  ]
}
