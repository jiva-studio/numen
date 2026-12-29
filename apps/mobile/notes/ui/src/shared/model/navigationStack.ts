import { computed, shallowRef, type Ref } from 'vue'

/**
 * The screens the person opened, one over another; `top` is the one in front, null on the home screen. `push` leaves
 * the stack as it is when the screen is already in front, and `replace` puts the screen in place of the one in front, so
 * Back leads past it. `back` is the step of the person: it calls the listeners of `onBack` with the screen still in
 * front, then removes the screen, while `pop` only removes it. `onBack` returns the stop of its listener.
 */
export interface NavigationStack<T> {
  readonly top: Readonly<Ref<T | null>>
  readonly depth: Readonly<Ref<number>>
  readonly push: (screen: T) => void
  readonly replace: (screen: T) => void
  readonly pop: () => void
  readonly back: () => void
  readonly onBack: (listener: () => void) => () => void
}

/**
 * A stack that also gives all its screens, the first opened first, and changes them in place with `update`, for one
 * that is known by another name now.
 */
export interface OwnedNavigationStack<T> extends NavigationStack<T> {
  readonly screens: Readonly<Ref<readonly T[]>>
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
    screens,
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
