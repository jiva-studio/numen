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
  let started = 0
  let taken = 0

  function take(revision: number, value: T): void {
    if (revision < taken) return
    taken = revision
    current.value = value
  }

  return {
    current,
    set: (value) => {
      started += 1
      take(started, value)
    },
    update: async (read) => {
      started += 1
      const own = started
      const answer = await read()
      if (answer.ok) take(own, answer.value)
      return answer
    },
  }
}
