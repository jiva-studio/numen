/** A group of props as one object, kept the same object while none of its values changes. */
import { computed, type ComputedRef } from 'vue'

/**
 * The object `get` answers, or the previous one when every value is the same. A caller that writes a group in
 * its template hands over a new object on every render; the parts drawn from the group redraw only when a value
 * in it changes.
 */
export function useSameObject<T extends object>(get: () => T): ComputedRef<T> {
  return computed<T>((previous) => {
    const next = get()
    if (previous === undefined) return next
    const keys = Object.keys(next) as (keyof T)[]
    const isSame =
      keys.length === Object.keys(previous).length &&
      keys.every((key) => previous[key] === next[key])
    return isSame ? previous : next
  })
}

/** Some values of a group; a value given as `undefined` counts as not given. */
type Given<T> = { readonly [K in keyof T]?: T[K] | undefined }

/** The defaults, each replaced by the value given for it. A value given as `undefined` keeps the default. */
export const fillDefaults = <T extends object>(defaults: T, given: Given<T> | undefined): T => {
  const filled = { ...defaults }
  for (const key of Object.keys(given ?? {}) as (keyof T)[]) {
    const value = given?.[key]
    if (value !== undefined) filled[key] = value as T[keyof T]
  }
  return filled
}

/** A group of props over its defaults, kept the same object while no value in it changes. */
export const useFilled = <T extends object>(
  defaults: T,
  getGiven: () => Given<T> | undefined,
): ComputedRef<T> => useSameObject(() => fillDefaults(defaults, getGiven()))
