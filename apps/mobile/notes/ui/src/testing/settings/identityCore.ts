/**
 * The identity of the phone of the stories, behind the real client: made, backed up, restored and deleted by the
 * buttons of the screen, with the devices of it and the link of the computer, which scans the code when a story says
 * so. A test sets the answers it is about in `answers`, which take the place of these.
 */
import { getNow } from '@numen/ui'
import {
  COMPUTER_IDENTITY,
  LINK_PHASE,
  LINK_TEXT,
  NEW_DEVICE,
  OTHER_DEVICE,
  RECOVERY_WORDS,
  REMOVAL_PENDING,
  createScriptedIdentityRpc,
  createWireIdentity,
  type IdentityAnswers,
} from '@/shared/testing/identityWire'

const DAY_MS = 24 * 60 * 60 * 1000

/** Another device of the identity, as ListDevices lists it. */
interface WireDevice {
  readonly name: string
  readonly fingerprint: string
  readonly addedAt: string
  readonly removal?: number
}

/** The identity a story starts with; `hasJoinedDevice` adds a device that joined it yesterday. */
interface StoryIdentity {
  readonly hasIdentity: boolean
  readonly isBackedUp: boolean
  readonly hasJoinedDevice: boolean
  readonly answers: IdentityAnswers | undefined
}

const createJoinedDevice = (): WireDevice => ({
  name: 'Studio iMac',
  fingerprint: '7C21 0A9F 33B8 E412 9D6C 05FA 81E7 2B90',
  addedAt: new Date(getNow() - DAY_MS).toISOString(),
})

export function createStoryIdentity({ hasIdentity, isBackedUp, hasJoinedDevice, answers }: StoryIdentity) {
  let identity = hasIdentity ? createWireIdentity({ isBackedUp }) : undefined
  let link: { phase: number; qrText?: string; peerName?: string; peerFingerprint?: string } | undefined
  let others: readonly WireDevice[] = [
    { ...OTHER_DEVICE, addedAt: '2026-03-12T09:00:00Z' },
    ...(hasJoinedDevice ? [createJoinedDevice()] : []),
  ]
  const rpc = createScriptedIdentityRpc({
    getIdentity: () => (identity === undefined ? {} : { identity }),
    generateRecoveryWords: () => ({ words: [...RECOVERY_WORDS] }),
    createIdentity: () => {
      identity = createWireIdentity({ isBackedUp: false })
      return { identity }
    },
    getRecoveryWords: () => ({ words: [...RECOVERY_WORDS] }),
    confirmRecoveryWords: () => {
      identity = createWireIdentity()
      return {}
    },
    startRestore: () => {
      identity = createWireIdentity(COMPUTER_IDENTITY)
      return {}
    },
    deleteIdentity: () => {
      identity = undefined
      return {}
    },
    listDevices: () => ({
      devices: [
        { name: 'Pixel 8', fingerprint: identity?.deviceFingerprint, addedAt: '2026-12-15T10:00:00Z', isThis: true },
        ...others,
      ],
    }),
    revokeDevice: ({ fingerprint }) => {
      others = others.map((one) => (one.fingerprint === fingerprint ? { ...one, removal: REMOVAL_PENDING } : one))
      return {}
    },
    startLink: () => {
      link = { phase: LINK_PHASE.waitingForPeer, qrText: LINK_TEXT }
      return { link }
    },
    getLink: () => ({ link }),
    decideLink: ({ approve }) => {
      link = { phase: approve ? LINK_PHASE.linked : LINK_PHASE.failed }
      if (approve) others = [...others, { ...NEW_DEVICE, addedAt: '2026-12-21T09:00:00Z' }]
      return {}
    },
    cancelLink: () => ({}),
    ...answers,
  })
  return {
    rpc,
    link: {
      /** The computer scans the code the phone shows, and the phone asks the person about it. */
      scanByNewDevice: (): void => {
        link = { phase: LINK_PHASE.confirmPeer, peerName: NEW_DEVICE.name, peerFingerprint: NEW_DEVICE.fingerprint }
      },
    },
  }
}
