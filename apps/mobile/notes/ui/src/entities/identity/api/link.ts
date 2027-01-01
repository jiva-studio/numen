/**
 * The calls of the link of a device to the identity by a QR code: the phone that has the identity shows the code and
 * answers for the new device, the phone with none reads the code of another device and answers for the identity it is
 * offered.
 */
import { createLinkClient, type IdentityFailure, type LinkInfo } from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import type { MobileClients } from '@/shared/api/clients'
import type { PhoneLink } from '../lib/link'
import { runChange } from './change'
import { describeFailure, runCall } from './failure'

export { createLinkPoll } from '@numen/core-client'

export interface LinkApi {
  /** Starts the link of a new device: the phone shows its QR code once the account server gave the link a channel. */
  showCode(): Promise<Result<PhoneLink, string>>
  /** Starts to join the identity of the device whose QR code holds the text. */
  readCode(text: string): Promise<Result<PhoneLink, string>>
  /** The link in progress. */
  getLink(): Promise<Result<PhoneLink, string>>
  /** The answer of the person on the phone that has the identity to the new device. */
  decide(isApproved: boolean): Promise<Result<undefined, string>>
  /** The answer of the person on the new phone to the identity it is offered. */
  confirmJoin(isApproved: boolean): Promise<Result<undefined, string>>
  /** Ends the link in progress. */
  cancel(): Promise<Result<undefined, string>>
}

const readLink = (link: LinkInfo): PhoneLink => ({
  phase: link.phase,
  qrText: link.qrText,
  peerName: link.peerName,
  peerFingerprint: link.peerFingerprint,
  accountFingerprint: link.accountFingerprint,
  reason: link.reason,
})

export function createLinkApi(rpc: MobileClients['identity'], onChange: () => void): LinkApi {
  const link = createLinkClient(rpc)
  const readAnswer = <T, U>(
    answer: Result<T, IdentityFailure>,
    read: (value: T) => U,
  ): Result<U, string> =>
    answer.ok ? asValue(read(answer.value)) : asFailure(describeFailure(answer.error))
  const done = (): undefined => undefined
  return {
    showCode: () =>
      runCall(async () => readAnswer(await link.startLink('host', 'show', ''), readLink)),
    readCode: (text) =>
      runCall(async () =>
        readAnswer(await link.startLink('joiner', 'scan', text.trim()), readLink),
      ),
    getLink: () => runCall(async () => readAnswer(await link.getLink(), readLink)),
    decide: (isApproved) =>
      runCall(async () => readAnswer(await link.decideLink(isApproved), done)),
    confirmJoin: (isApproved) =>
      runChange(onChange, async () => readAnswer(await link.confirmJoin(isApproved), done)),
    cancel: () => runCall(async () => readAnswer(await link.cancelLink(), done)),
  }
}
