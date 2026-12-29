/** An action that did not work: what did not work as `title`, and why as `reason`, a sentence without a full stop. */
export interface ActionFailure {
  readonly title: string
  readonly reason: string
}

/** The clause that says what does not work as a sentence without a full stop. */
export function getSentence(clause: string): string {
  const text = clause.trim().replace(/\.$/, '')
  return text.charAt(0).toUpperCase() + text.slice(1)
}

/**
 * Reports a failure to `onFailure` by its title and the clause that says why. A canceled call has an empty clause and
 * is not reported.
 */
export const createFailureReporter =
  (onFailure: (failure: ActionFailure) => void) =>
  (title: string, clause: string): void => {
    if (clause.trim() !== '') onFailure({ title, reason: getSentence(clause) })
  }
