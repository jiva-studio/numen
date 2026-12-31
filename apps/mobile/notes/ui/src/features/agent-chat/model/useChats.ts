import { computed, ref, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import {
  findRunReply,
  getReplyActions,
  getReplyLine,
  getUndoneText,
  setRunUndo,
  type Chat,
  type ChatTurn,
  type LiveTurn,
  type Reply,
  type ReplyAction,
  type ReplyUndo,
} from '../lib/chat'
import { createLastChat } from './createLastChat'
import { createTurnSender, type ChatsOptions, type SendSnapshot } from './sendTurn'
import { useChatArchive } from './useChatArchive'

/** The answer above the bar: the chat it belongs to, its progress, and the run of the agent that changed notes, if any. */
interface ShownAnswer extends LiveTurn {
  readonly chatId: string
  readonly run: number
  readonly previous: readonly ChatTurn[]
  readonly agentRun?: string
}

/** The card above the bar: the answer, what the person can do with it, and the line that says how its undo went. */
interface Card extends Omit<ShownAnswer, 'run'> {
  readonly actions: readonly ReplyAction[]
  readonly note?: string | undefined
}

/** The reply the agent is giving now, the chat it goes to, and the run it is of. */
interface Live {
  readonly chatId: string
  readonly run: number
  readonly turn: LiveTurn
}

/**
 * A question is reserved in the history before dispatch. The answer card and the chat share its run.
 * A question outside a chat continues the chat of the last message sent on this phone while it is recent.
 */
export function useChats(options: ChatsOptions) {
  const chats = ref<readonly Chat[]>([])
  // The history of the core keeps no list of the notes an undo kept, only that the run is undone.
  const undone = new Map<string, ReplyUndo>()
  const archive = useChatArchive(options.history, chats, {
    readRunReplies: async (vaultRuns, since) =>
      addUndone(await options.readRunReplies(options.vaultId, vaultRuns, since), undone),
  })
  const live = shallowRef<Live | null>(null)
  const shown = shallowRef<ShownAnswer | null>(null)
  const isShownOn = (run: number): boolean => shown.value !== null && shown.value.run === run

  const showTurn = (chatId: string, run: number, turn: LiveTurn): void => {
    if (live.value?.run === run) live.value = { chatId, run, turn }
    const card = shown.value
    if (card?.run === run) {
      const previous = card.chatId === chatId ? card.previous : []
      shown.value = { chatId, run, previous, ...turn }
    }
  }

  const settle = (chatId: string, run: number, reply: Reply): void => {
    if (live.value?.run === run) live.value = null
    if (shown.value?.run === run)
      shown.value = {
        chatId,
        run,
        previous: shown.value.previous,
        step: '',
        text: getReplyLine(reply),
        isRunning: false,
        ...(reply.run ? { agentRun: reply.run } : {}),
      }
  }

  const start = (chatId: string, run: number, isCard: boolean, text: string) => {
    const waiting: LiveTurn = { step: '', text: '', isRunning: true }
    live.value = { chatId, run, turn: waiting }
    shown.value = isCard
      ? { chatId, run, previous: getPrevious(shown.value, chatId, text), ...waiting }
      : null
  }
  const drop = (run: number): void => {
    if (live.value?.run === run) live.value = null
    if (isShownOn(run)) shown.value = null
  }
  const lastChat = createLastChat(options.vaultId, options.storage)
  const sender = createTurnSender(options, chats, archive, {
    answer: { start, showTurn, settle, drop },
    lastChat,
  })
  const startChat = (): string => {
    const id = crypto.randomUUID()
    lastChat.forget()
    archive.append({ id, title: '', turns: [], when: '' })
    return id
  }
  // Each reading of the chat list checks that the chats being answered are still there.
  watch(archive.catalogue.page, () => runInBackground(sender.stopDeletedChats(), reportFailure))

  return {
    chats,
    archive,
    card: computed(() => shown.value && createCard(shown.value, chats.value)),
    /** The answer the agent is giving now, and the stop of every answer, which keeps what the agent wrote. */
    answers: { live: computed(() => live.value), stop: sender.stopAnswers },
    send: (text: string, inChat: string | null, snapshot: SendSnapshot = {}): void =>
      runInBackground(sender.sendTo(text, inChat, snapshot), reportFailure),
    /** Starts an empty chat, which ends the one before it, and returns its id. */
    startChat,
    dismiss: (): void => {
      shown.value = null
    },
    undo: (run: string): void =>
      runInBackground(undoReply(chats, run, { ...options, undone }), reportFailure),
  }
}

async function undoReply(
  chats: Ref<readonly Chat[]>,
  run: string,
  options: Pick<ChatsOptions, 'undo' | 'vaultId'> & { readonly undone: Map<string, ReplyUndo> },
): Promise<void> {
  const reply = findRunReply(chats.value, run)
  if (!reply || !getReplyActions(reply).includes('undo')) return
  chats.value = setRunUndo(chats.value, run, { ...reply.undo, isOffered: false })
  const undone = await options.undo(options.vaultId, run)
  const undo = undone.ok
    ? { isOffered: false, note: getUndoneText(undone.value) }
    : { isOffered: true, note: undone.error }
  if (!undo.isOffered) options.undone.set(run, undo)
  chats.value = setRunUndo(chats.value, run, undo)
}

function addUndone(
  replies: Awaited<ReturnType<ChatsOptions['readRunReplies']>>,
  undone: ReadonlyMap<string, ReplyUndo>,
) {
  return new Map(
    [...replies].map(([run, reply]) => {
      const undo = undone.get(run)
      return [run, reply.undo && undo ? { ...reply, undo } : reply]
    }),
  )
}

function getPrevious(card: ShownAnswer | null, chatId: string, text: string): readonly ChatTurn[] {
  if (card?.chatId !== chatId) return []
  return [...card.previous, { isMine: false, text: card.text }, { isMine: true, text }]
}

function createCard(answer: ShownAnswer, chats: readonly Chat[]): Card {
  const { chatId, previous, step, text, isRunning, agentRun = '' } = answer
  const reply = agentRun === '' ? undefined : findRunReply(chats, agentRun)
  const actions = reply ? getReplyActions(reply) : []
  return { chatId, previous, step, text, isRunning, agentRun, actions, note: reply?.undo?.note }
}
