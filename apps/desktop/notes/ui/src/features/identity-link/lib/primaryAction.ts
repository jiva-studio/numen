import { t } from '@/shared/lib/t'
import type { LinkView } from './phases'

/** The one step forward of a link dialog: its label and whether it can be pressed now. */
export interface PrimaryAction {
  label: string
  isDisabled: boolean
}

/** What the dialog knows around its view: a call is running, the field holds text, the link is pasted. */
export interface PrimaryState {
  isBusy: boolean
  hasInput: boolean
  isPasting: boolean
}

type LabelKey = 'link.approve' | 'link.join' | 'common.tryAgain'

const LABEL_KEYS: Partial<Record<LinkView, LabelKey>> = {
  peer: 'link.approve',
  account: 'link.join',
  stalled: 'common.tryAgain',
  refused: 'common.tryAgain',
  failed: 'common.tryAgain',
}

export function getPrimaryAction(view: LinkView, state: PrimaryState): PrimaryAction | undefined {
  if (view === 'scan') {
    return state.isPasting
      ? { label: t('link.use'), isDisabled: state.isBusy || !state.hasInput }
      : undefined
  }
  const key = LABEL_KEYS[view]
  if (key === undefined) return undefined
  return { label: t(key), isDisabled: state.isBusy }
}
