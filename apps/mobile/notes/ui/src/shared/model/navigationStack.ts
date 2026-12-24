import { computed, shallowRef, type Ref } from 'vue'

/** The screens the person opened, one over another. Nothing under them stands for the home screen. */
export interface NavigationStack<T> {
  /** The screen in front, null on the home screen. */
  readonly top: Readonly<Ref<T | null>>
  readonly depth: Readonly<Ref<number>>
  /** Opens the screen over the one in front; the screen already in front stays as it is. */
  readonly push: (screen: T) => void
  /** Puts the screen in place of the one in front, so Back leads past it. */
  readonly replace: (screen: T) => void
  readonly pop: () => void
  /** Leaves the screen in front as the person does with Back. */
  readonly back: () => void
  /** Calls `listener` each time the person goes back, before the screen in front is left; returns the stop of it. */
  readonly onBack: (listener: () => void) => () => void
}

/** A stack that also changes the screens on it in place with `update`, for one that is known by another name now. */
export interface OwnedNavigationStack<T> extends NavigationStack<T> {
  readonly update: (change: (screen: T) => T) => void
}

export function createNavigationStack<T>(
  isSame: (one: T, other: T) => boolean = Object.is,
): OwnedNavigationStack<T> {
  const screens = shallowRef<readonly T[]>([])
  const listeners = new Set<() => void>()
  const top = computed(() => screens.value.at(-1) ?? null)

  const pop = (): void => {
    screens.value = screens.value.slice(0, -1)
  }

  return {
    top,
    depth: computed(() => screens.value.length),
    push: (screen) => {
      if (top.value !== null && isSame(top.value, screen)) return
      screens.value = [...screens.value, screen]
    },
    replace: (screen) => {
      screens.value = [...screens.value.slice(0, -1), screen]
    },
    pop,
    back: () => {
      for (const listener of listeners) listener()
      pop()
    },
    onBack: (listener) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
    update: (change) => {
      screens.value = screens.value.map(change)
    },
  }
}
