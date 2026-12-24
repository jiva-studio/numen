/** A call that may change which identity the phone has. */
import type { Result } from '@numen/result'
import { runCall } from './failure'

/** Runs the call, then `onChange`, also after a call that failed. */
export async function runChange<T>(
  onChange: () => void,
  call: () => Promise<Result<T, string>>,
  format?: (error: unknown) => string,
): Promise<Result<T, string>> {
  const result = await runCall(call, format)
  onChange()
  return result
}
