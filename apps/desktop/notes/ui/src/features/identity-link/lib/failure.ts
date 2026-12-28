import type { LinkInfo } from '@/entities/identity'
import { t } from '@/shared/lib/t'
import { getLinkReason } from './linkReason'
import type { LinkView } from './phases'

/** What a link dialog says when the link stopped: its heading and the reason under it. */
export interface LinkFailure {
  heading: string
  message: string
}

/** The failure a view shows, or none while the link goes on. A refusal says the problem the core gave. */
export function getLinkFailure(
  view: LinkView,
  link: LinkInfo | undefined,
  problem: string,
): LinkFailure | undefined {
  switch (view) {
    case 'stalled':
      return { heading: t('link.notStartedTitle'), message: t('link.serverUnavailable') }
    case 'refused':
      return { heading: t('link.notStartedTitle'), message: problem }
    case 'failed':
      return { heading: t('link.failedTitle'), message: getLinkReason(link?.reason) }
    default:
      return undefined
  }
}
