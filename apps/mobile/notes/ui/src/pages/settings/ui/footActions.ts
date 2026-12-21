/** The actions each page of the settings floats beside Back; a page not named here has Back alone. */
import { markRaw } from 'vue'
import { Copy, Plus, Share } from '@lucide/vue'
import type { FootAction } from '@numen/mobile-ui'
import { DEVICE_LINK_WORDS } from '@/features/device-link'
import { WORDS } from '../words'

const confirm = (text: string): FootAction => ({ id: 'confirm', label: text, text, tone: 'positive' })

const WORDS_ACTIONS: readonly FootAction[] = [
  { id: 'save', label: WORDS.save, icon: markRaw(Share) },
  { id: 'copy', label: WORDS.copy, icon: markRaw(Copy) },
  confirm(WORDS.written),
]

/** The titles of the pages of the identity under its own. */
export const ACCOUNT_TITLES: Readonly<Partial<Record<string, string>>> = {
  create: WORDS.yourWords,
  words: WORDS.recoveryWords,
  check: WORDS.checkWords,
  restore: WORDS.restoreFromWords,
  link: DEVICE_LINK_WORDS.linkNewDevice,
  scan: DEVICE_LINK_WORDS.useExisting,
}

/** The titles of the pages that are not a section: those of the identity, the plans and the themes. */
export const PAGE_TITLES: Readonly<Partial<Record<string, string>>> = {
  ...ACCOUNT_TITLES,
  plans: WORDS.changePlan,
  theme: WORDS.theme,
}

export const FOOT_ACTIONS: Readonly<Partial<Record<string, readonly FootAction[]>>> = {
  sync: [{ id: 'new-vault', label: WORDS.newVault, text: WORDS.newVault, icon: markRaw(Plus) }],
  create: WORDS_ACTIONS,
  words: WORDS_ACTIONS,
  check: [confirm(WORDS.continue)],
  restore: [confirm(WORDS.restore)],
}

/** The action the camera page floats beside Back once the link failed. */
export const SCAN_AGAIN: readonly FootAction[] = [
  { id: 'scan-again', label: WORDS.tryAgain, text: WORDS.tryAgain, tone: 'positive' },
]
