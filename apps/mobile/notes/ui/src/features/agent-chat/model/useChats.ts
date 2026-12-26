import { computed, ref, shallowRef, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import {
  findRunReply,
  getReplyActions,
  getReplyLine,
  getUndoneText,
  setRunUndo,
  type Chat,
  type LiveTurn,
  type Reply,
  type ReplyAction,
  type ReplyUndo,
} from '../lib/chat'
import { WORDS } from '../words'
import { createTurnSender, type ChatsOptions, type SendSnapshot } from './sendTurn'
import { useChatArchive } from './useChatArchive'

/** The answer above the bar: the chat it belongs to, its progress, and the run of the agent that changed notes, if any. */
interface ShownAnswer extends LiveTurn {
  readonly chatId: string
  readonly run: number
  readonly agentRun?: string
}

/** The card above the bar: the answer, what the person can do with it, and the line that says how its undo went. */
interface Card extends ShownAnswer {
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
 * An archived question is reserved before dispatch. The answer card and the chat share its run.
 * Each new question outside a saved chat starts its own conversation.
 */
export function useChats(options: ChatsOptions) {
  const chats = ref<readonly Chat[]>(options.initial)
  // The history of the core keeps the notes a run changed, not that the run was undone.
  const undone = new Map<string, ReplyUndo>()
  const archive = options.history
    ? useChatArchive(options.history, chats, {
        search: options.searchHistory,
        readRunReplies: async (vaultRuns, since) =>
          addUndone(await options.readRunReplies(options.vaultId, vaultRuns, since), undone),
      })
    : undefined
  const live = shallowRef<Live | null>(null)
  const shown = shallowRef<ShownAnswer | null>(null)
  const isShownOn = (run: number): boolean => shown.value !== null && shown.value.run === run

  const showTurn = (chatId: string, run: number, turn: LiveTurn): void => {
    if (live.value?.run === run) live.value = { chatId, run, turn }
    if (isShownOn(run)) shown.value = { chatId, run, ...turn }
  }

  const settle = (chatId: string, run: number, reply: Reply): void => {
    if (live.value?.run === run) live.value = null
    if (isShownOn(run))
      shown.value = {
        chatId,
        run,
        step: '',
        text: getReplyLine(reply),
        isRunning: false,
        ...(reply.run ? { agentRun: reply.run } : {}),
      }
  }

  const start = (chatId: string, run: number, isCard: boolean) => {
    const waiting: LiveTurn = { step: '', text: '', isRunning: true }
    live.value = { chatId, run, turn: waiting }
    shown.value = isCard ? { chatId, run, ...waiting } : null
  }
  const drop = (run: number): void => {
    if (live.value?.run === run) live.value = null
    if (isShownOn(run)) shown.value = null
  }
  const sender = createTurnSender(options, chats, archive, { start, showTurn, settle, drop })
  // Each reading of the chat list checks that the chats being answered are still there.
  if (archive)
    watch(archive.catalogue.page, () => runInBackground(sender.stopDeletedChats(), reportFailure))

  return {
    chats,
    archive,
    card: computed(() => shown.value && createCard(shown.value, chats.value)),
    live: computed(() => live.value),
    send: (text: string, inChat: string | null, snapshot: SendSnapshot = {}): void =>
      runInBackground(sender.sendTo(text, inChat, snapshot), reportFailure),
    dismiss: (): void => {
      shown.value = null
    },
    undo: (run: string): void =>
      runInBackground(undoReply(chats, run, { ...options, undone }), reportFailure),
    remember: sender.remember,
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
    ? { isOffered: false, note: getUndoneText(undone.value, WORDS) }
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
      return [run, undo ? { ...reply, undo } : reply]
    }),
  )
}

function createCard(answer: ShownAnswer, chats: readonly Chat[]): Card {
  const { chatId, run, step, text, isRunning, agentRun = '' } = answer
  const reply = agentRun === '' ? undefined : findRunReply(chats, agentRun)
  const actions = reply ? getReplyActions(reply) : []
  return { chatId, run, step, text, isRunning, agentRun, actions, note: reply?.undo?.note }
}
