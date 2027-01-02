import { Check, Copy, ThumbsDown, ThumbsUp } from '@lucide/vue'
import type { IconAction } from '@numen/mobile-ui'
import { t } from '@/shared/lib/t'

/** What the icons under a reply do: copy it, or rate it. */
export type ReplyIcon = 'copy' | 'up' | 'down'

/** What the icons under a reply show: the rating that was sent, and that the reply was copied a moment ago. */
export interface ReplyMarks {
  readonly rating?: 'up' | 'down'
  readonly isCopied?: boolean
}

/** Lists the icons under a finished reply. */
export const getReplyIcons = ({ rating, isCopied }: ReplyMarks = {}): readonly (IconAction & {
  readonly id: ReplyIcon
})[] => [
  isCopied
    ? { id: 'copy', text: t('chat.copied'), icon: Check }
    : { id: 'copy', text: t('chat.copy'), icon: Copy },
  { id: 'up', text: t('chat.goodReply'), icon: ThumbsUp, isMarked: rating === 'up' },
  { id: 'down', text: t('chat.reportReply'), icon: ThumbsDown, isMarked: rating === 'down' },
]
