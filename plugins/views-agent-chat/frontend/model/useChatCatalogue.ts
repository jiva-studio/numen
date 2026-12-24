import { onScopeDispose, ref, shallowRef } from 'vue'
import type { chathistory } from '@numen/plugin-sdk/contracts'
import { WORDS } from '../words'

type Catalogue = Pick<chathistory.ChatHistoryApi, 'listChats' | 'watchChanges'>
type Order = Pick<chathistory.ChatQuery, 'sort' | 'order'>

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

  async function read(isNextPage: boolean) {
    const current = ++request
    isLoading.value = true
    const result = await history.listChats({
      ...order.value,
      cursor: isNextPage ? cursor.value : '',
    })
    if (current !== request) return
    isLoading.value = false
    if (!result.ok) {
      if (isNextPage && result.error.code === 'failed_precondition') return read(false)
      error.value = result.error
      if (result.error.code === 'vault_changed') rows.value = []
      return
    }
    const page = result.value
    if (isNextPage && revision !== page.revision) return read(false)
    error.value = undefined
    rows.value = isNextPage ? [...rows.value, ...page.chats] : page.chats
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
    for (;;) {
      const next = await changes.next()
      if (signal.aborted) return
      if (next.done) {
        if (next.value) error.value = next.value
        return
      }
      if (next.value !== revision) await read(false)
    }
  }

  async function open(sort: Order = order.value) {
    subscription?.abort()
    const controller = new AbortController()
    subscription = controller
    order.value = sort
    cursor.value = ''
    await read(false)
    if (controller.signal.aborted) return
    watch(controller.signal).catch(() => {
      if (!controller.signal.aborted) {
        error.value = { code: 'unavailable', message: WORDS.chatUnavailable }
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
