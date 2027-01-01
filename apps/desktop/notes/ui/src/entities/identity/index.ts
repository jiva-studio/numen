/** The account identity of this device: its fingerprints, and the calls that keep or delete it. */
export { createIdentityStore, type IdentityStore } from './model/identity'
export { createIdentityApi, type IdentityApi } from './api/identity'
export { createLinkPoll } from './api/linkPoll'
export { hasKnownRecoveryWords, parseRecoveryWords } from './api/recoveryWords'
export { default as AccountNeeded } from './ui/AccountNeeded.vue'
export type { AccountPlugin } from './model/account'
export type {
  DeviceInfo,
  DeviceRemoval,
  IdentityInfo,
  KitProof,
  LinkInfo,
  LinkMode,
  LinkPhase,
  LinkRole,
  WordAnswer,
} from './lib/types'
