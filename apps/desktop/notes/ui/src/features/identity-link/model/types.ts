/** What the devices of the identity need from the identity of this window. */
import type { Ref } from 'vue'
import type { Result } from '@numen/result'
import type { DeviceInfo, LinkInfo } from '@/entities/identity'
import type { MessageWriter } from '@/shared/model/notices/messages'
import type { LinkView } from '../lib/phases'
import type { LinkCalls } from '../lib/types'

/** The devices of the identity, the revoke of one and the link of a new one. */
export interface DeviceCalls {
  readonly list: Readonly<Ref<readonly DeviceInfo[]>>
  readonly writeMessage: MessageWriter
  load(): Promise<void>
  revoke(fingerprint: string): Promise<Result<undefined, string>>
  readonly link: LinkCalls
}

/** The dialog of a new device as it is drawn: the step, the link and what the buttons offer. */
export interface JoinState {
  readonly view: LinkView
  readonly hint: string
  readonly link: LinkInfo | undefined
  readonly problem: string
  readonly isInvalidText: boolean
  readonly isBusy: boolean
  readonly phase: ScanPhase
  readonly attempt: number
  readonly text: string
  readonly hasInput: boolean
  readonly isPasting: boolean
  readonly extra: LinkExtra | undefined
}

/** The dialog of a device that has the account as it is drawn. */
export interface HostState {
  readonly view: LinkView
  readonly link: LinkInfo | undefined
  readonly problem: string
  readonly isBusy: boolean
  readonly extra: LinkExtra | undefined
}

/** The extra button of a link dialog: the camera step offers to paste, the QR step to copy. */
interface LinkExtra {
  readonly label: string
  readonly isDisabled: boolean
}

/** What the scan form of the dialog of a new device shows. */
type ScanPhase = 'camera' | 'paste'
