/** The actions each page of the settings floats beside Back; a page not named here has Back alone. */
import { markRaw } from 'vue'
import { Copy, Plus, Share } from '@lucide/vue'
import type { FootAction } from '@numen/mobile-ui'
import { t, type TextKey } from '@/shared/lib/t'

const confirm = (key: TextKey): FootAction => ({
  id: 'confirm',
  get label() {
    return t(key)
  },
  get text() {
    return t(key)
  },
  tone: 'positive',
})

const WORDS_ACTIONS: readonly FootAction[] = [
  {
    id: 'save',
    get label() {
      return t('settings.identity.save')
    },
    icon: markRaw(Share),
  },
  {
    id: 'copy',
    get label() {
      return t('settings.identity.copy')
    },
    icon: markRaw(Copy),
  },
  confirm('settings.identity.written'),
]

/** The titles of the pages of the identity under its own. */
export const ACCOUNT_TITLES: Readonly<Partial<Record<string, TextKey>>> = {
  create: 'settings.identity.yourWords',
  words: 'settings.identity.recoveryWords',
  check: 'settings.identity.checkWords',
  restore: 'settings.identity.restoreFromWords',
  link: 'deviceLink.linkNewDevice',
  scan: 'deviceLink.useExisting',
}

/** The titles of the pages that are not a section: those of the identity, the plans and the themes. */
export const PAGE_TITLES: Readonly<Partial<Record<string, TextKey>>> = {
  ...ACCOUNT_TITLES,
  plans: 'settings.subscription.changePlan',
  theme: 'settings.appearance.theme',
}

export const FOOT_ACTIONS: Readonly<Partial<Record<string, readonly FootAction[]>>> = {
  sync: [
    {
      id: 'new-vault',
      get label() {
        return t('settings.sync.newVault')
      },
      get text() {
        return t('settings.sync.newVault')
      },
      icon: markRaw(Plus),
    },
  ],
  create: WORDS_ACTIONS,
  words: WORDS_ACTIONS,
  check: [confirm('settings.identity.continue')],
  restore: [confirm('settings.identity.restore')],
}

/** The action the camera page floats beside Back once the link failed. */
export const SCAN_AGAIN: readonly FootAction[] = [
  {
    id: 'scan-again',
    get label() {
      return t('settings.tryAgain')
    },
    get text() {
      return t('settings.tryAgain')
    },
    tone: 'positive',
  },
]
