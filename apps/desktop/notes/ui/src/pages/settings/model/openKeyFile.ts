import { runInBackground } from '@numen/ui'
import type { KeyFileState, KeyFileStore } from '@/entities/key-file'

/**
 * Reads how the keys are kept and returns it; where the key file is locked it also asks for the
 * passphrase, without waiting for the answer.
 */
export async function openKeyFile(
  keyFile: Pick<KeyFileStore, 'load' | 'askWhenNeeded'>,
): Promise<KeyFileState | undefined> {
  const found = await keyFile.load()
  if (found?.isLocked) runInBackground(keyFile.askWhenNeeded(), () => undefined)
  return found
}
