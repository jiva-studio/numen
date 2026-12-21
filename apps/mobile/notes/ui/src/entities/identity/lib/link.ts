/**
 * The link of a device to the identity by a QR code, as the core holds it. The phone that has the identity shows the
 * code and approves the new device; the phone with none reads the code of another device and joins its identity.
 */

/** Where the link stands. */
export type LinkPhase =
  | 'waitingForChannel'
  | 'waitingForPeer'
  | 'confirmPeer'
  | 'waitingForAccept'
  | 'publishing'
  | 'confirmAccount'
  | 'linked'
  | 'failed'

/** Why a link failed. */
export type LinkReason =
  'declined' | 'deviceHasIdentity' | 'staleChain' | 'cancelled' | 'expired' | 'invalid'

/** What the phone shows of the link in progress. It holds no key. */
export interface PhoneLink {
  readonly phase: LinkPhase
  /** The text of the QR code on the phone that shows it; empty until the account server gave the link a channel. */
  readonly qrText: string
  /** The name and fingerprint of the other device. */
  readonly peerName: string
  readonly peerFingerprint: string
  /** The fingerprint of the identity the new device joins. */
  readonly accountFingerprint: string
  readonly reason: LinkReason | undefined
}

/** Whether the link is over: linked, or failed. */
export const isLinkEnded = (link: PhoneLink): boolean =>
  link.phase === 'linked' || link.phase === 'failed'
