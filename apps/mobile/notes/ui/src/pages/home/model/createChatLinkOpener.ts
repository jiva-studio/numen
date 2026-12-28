import type { Result } from '@numen/result'
import type { VaultFile } from '@/entities/file'
import {
  readReplyDestination,
  type AgentScreenContext,
  type ChatTarget,
} from '@/features/agent-chat'
import { t } from '@/shared/lib/t'
import type { NavigationStack } from '@/shared/model/navigationStack'
import type { HomePage } from '../lib/home'

interface ChatLinkOptions {
  readonly stack: NavigationStack<HomePage>
  readonly getScreen: () => AgentScreenContext | undefined
  readonly leaveNote: () => Promise<boolean>
  readonly read: (
    target: ChatTarget,
    isCurrent: () => boolean,
  ) => Promise<Result<undefined, string>>
  readonly onOpen: (chatId: string) => void
  readonly onError: (message: string) => void
  readonly openFile: (path: string) => void
}

/** A link from a reply and a search hit use the same vault-bound reader. */
export function createChatLinkOpener(options: ChatLinkOptions) {
  const { stack } = options
  let request = 0

  async function open(target: ChatTarget): Promise<void> {
    const own = ++request
    const previous = stack.top.value
    const isCurrent = () => own === request && previous === stack.top.value
    if (!(await options.leaveNote()) || !isCurrent()) return
    const read = await options.read(target, isCurrent)
    if (!isCurrent()) return
    if (!read.ok) {
      options.onError(read.error)
      return
    }
    const screen = options.getScreen()
    const origin = screen && { ...screen, isPrevious: true as const }
    const page = { kind: 'chat', id: target.chatId, origin, target: { ...target } } as const
    options.onOpen(target.chatId)
    if (previous?.kind === 'chat' && previous.id === target.chatId) stack.replace(page)
    else stack.push(page)
  }

  async function follow(href: string, files: readonly VaultFile[]): Promise<void> {
    const target = readReplyDestination(href, files)
    if (target.kind === 'chat') return open(target)
    request++
    if (target.kind === 'file') options.openFile(target.path)
    if (target.kind === 'invalid') options.onError(t('chat.chatUnavailable'))
  }

  return { open, follow }
}
