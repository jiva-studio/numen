import { onScopeDispose, ref, shallowRef } from 'vue'
import { chathistory } from '@numen/plugin-sdk/contracts'
import { t } from '../lib/t'

type Catalogue = Pick<chathistory.ChatHistoryApi, 'listChats' | 'watchChanges'>
type Order = Pick<chathistory.ChatQuery, 'sort' | 'order'>

const UNAVAILABLE: chathistory.HistoryError = {
  code: 'unavailable',
  get message() {
    return t('chat.unavailable')
  },
}

/** The list owns its cursor and subscription for the lifetime of the vault view. */
export function useChatCatalogue(history: Catalogue) {
  const rows = shallowRef<readonly chathistory.ChatSummary[]>([])
  const error = shallowRef<chathistory.HistoryError>()
  const isLoading = ref(false)
  const order = shallowRef<Order>({ sort: 'lastMessageAt', order: 'desc' })
  const cursor = ref('')
  let revision = 0
  let request = 0
  let subscription: AbortController | undefined

  async function read(isNextPage: boolean, count = rows.value.length): Promise<void> {
    const current = ++request
    isLoading.value = true
    const result = isNextPage
      ? await history.listChats({ ...order.value, cursor: cursor.value })
      : await chathistory.readChats(history, order.value, count)
    if (current !== request) return
    isLoading.value = false
    if (!result.ok) {
      error.value = result.error
      if (result.error.code === 'vault_changed') rows.value = []
      return
    }
    const page = result.value
    // A change since the loaded pages were read reaches them only by reading them again.
    if (isNextPage && revision !== page.revision) {
      return read(false, rows.value.length + page.chats.length)
    }
    error.value = undefined
    const loaded = { revision, chats: rows.value, nextCursor: cursor.value }
    rows.value = isNextPage ? chathistory.appendChats(loaded, page).chats : page.chats
    cursor.value = page.nextCursor
    revision = page.revision
  }

  async function watch(signal: AbortSignal) {
    while (!signal.aborted) {
      const changes = history.watchChanges(revision, signal)
      await followChanges(changes, signal)
      if (signal.aborted) return
      await new Promise<void>((resolve) => setTimeout(resolve, 1000))
      if (!signal.aborted) await read(false)
    }
  }

  async function followChanges(
    changes: ReturnType<Catalogue['watchChanges']>,
    signal: AbortSignal,
  ) {
    for await (const change of changes) {
      if (signal.aborted) return
      if (!change.ok) {
        error.value = change.error
        return
      }
      if (change.value !== revision) await read(false)
    }
  }

  async function open(sort: Order = order.value) {
    subscription?.abort()
    const controller = new AbortController()
    subscription = controller
    const isSameOrder = sort.sort === order.value.sort && sort.order === order.value.order
    order.value = sort
    cursor.value = ''
    await read(false, isSameOrder ? rows.value.length : 0)
    if (controller.signal.aborted) return
    watch(controller.signal).catch(() => {
      if (!controller.signal.aborted) {
        error.value = UNAVAILABLE
      }
    })
  }

  async function loadMore() {
    if (cursor.value && !isLoading.value) await read(true)
  }

  onScopeDispose(() => {
    request++
    subscription?.abort()
  })

  return { rows, order, cursor, error, isLoading, open, loadMore }
}
