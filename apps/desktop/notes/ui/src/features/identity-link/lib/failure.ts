import type { LinkInfo } from '@/entities/identity'
import { WORDS as words } from '../words'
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
      return { heading: words.linkStalledTitle, message: words.linkStalled }
    case 'refused':
      return { heading: words.linkRefusedTitle, message: problem }
    case 'failed':
      return { heading: words.linkFailedTitle, message: words.linkReason(link?.reason) }
    default:
      return undefined
  }
}
