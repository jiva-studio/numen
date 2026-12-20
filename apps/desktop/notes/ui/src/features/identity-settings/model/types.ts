import type { Ref } from 'vue'
import type { Result } from '@numen/result'
import type { IdentityInfo, KitProof, WordAnswer } from '@/entities/identity'
import type { MessageWriter } from '@/shared/model/notices/messages'

/**
 * The identity of this device. The recovery words and the sheets of a kit pass through the calls that
 * take them and are not held here; the sheets of a new kit stay in the core.
 */
export interface IdentityCalls {
  readonly identity: Readonly<Ref<IdentityInfo | undefined>>
  readonly writeMessage: MessageWriter
  load(): Promise<void>
  /** Reads the identity again at each change the core reports, until `signal` aborts. */
  watch(signal: AbortSignal): Promise<void>
  create(words: readonly string[]): Promise<Result<IdentityInfo, string>>
  delete(): Promise<Result<void, string>>
  readonly recovery: {
    generateWords(): Promise<Result<readonly string[], string>>
    restore(proof: KitProof, signal?: AbortSignal): Promise<Result<IdentityInfo, string>>
    saveKit(proof?: KitProof): Promise<Result<boolean, string>>
    getWords(): Promise<Result<readonly string[], string>>
    confirmWords(answers: readonly WordAnswer[]): Promise<Result<void, string>>
  }
}
