import { shallowRef, type ShallowRef } from 'vue'
import type { Result } from '@numen/result'

/** A value kept in memory between the reads that bring it. */
export interface KnownValue<T> {
  readonly current: Readonly<ShallowRef<T>>
  /** Replaces the value. A read that began before is dropped when it answers. */
  set(value: T): void
  /**
   * Runs the read and takes its value, unless a later read already brought one or the value was set meanwhile. A failed
   * read leaves the value. Returns the answer of the read.
   */
  update(read: () => Promise<Result<T, string>>): Promise<Result<T, string>>
}

export function createKnownValue<T>(initial: T): KnownValue<T> {
  const current: ShallowRef<T> = shallowRef(initial)
  let lastRevision = 0
  let appliedRevision = 0

  function apply(revision: number, value: T): void {
    if (revision < appliedRevision) return
    appliedRevision = revision
    current.value = value
  }

  return {
    current,
    set: (value) => {
      lastRevision += 1
      apply(lastRevision, value)
    },
    update: async (read) => {
      lastRevision += 1
      const revision = lastRevision
      const answer = await read()
      if (answer.ok) apply(revision, answer.value)
      return answer
    },
  }
}
