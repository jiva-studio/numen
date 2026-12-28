export { createIdentityApi, type IdentityApi } from './api/identity'
export { parseRecoveryWords } from './api/recoveryWords'
export type { PhoneDevice } from './lib/devices'
export type { LinkApi } from './api/link'
export { formatRecoveryWords, type PhoneIdentity, type WordAnswer } from './lib/identity'
export { isLinkEnded, type LinkReason, type PhoneLink } from './lib/link'
export {
  createDevicesState,
  readSeenAt,
  writeSeenAt,
  writeDismissedDevice,
  type DevicesState,
} from './model/devicesState'
export { createKnownIdentity, readIdentity, type KnownIdentity } from './model/knownIdentity'
export { default as RecoveryWordList } from './ui/RecoveryWordList.vue'
