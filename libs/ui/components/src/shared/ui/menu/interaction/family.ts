/**
 * The menus open together, a menu and the submenus under it. A press inside one of them is not
 * outside the others, so a menu that listens to the window leaves it to the menu it landed in.
 */
import { inject, provide } from 'vue'
import { isInside } from './outside'

export interface MenuFamily {
  /** Takes the element a menu is drawn in, and drops the one it was drawn in before. */
  readonly replace: (previous: HTMLElement | null, current: HTMLElement | null) => void
  /** Whether the event began inside a menu of the family other than the given one. */
  readonly isInOther: (own: HTMLElement | null, event: Event) => boolean
}

export function createMenuFamily(): MenuFamily {
  const elements = new Set<HTMLElement>()
  return {
    replace(previous, current) {
      if (previous) elements.delete(previous)
      if (current) elements.add(current)
    },
    isInOther(own, event) {
      return [...elements].some((element) => element !== own && isInside(element, event))
    },
  }
}

const FAMILY = Symbol('menu-family')

/** The family of the menu this one is drawn under, or a new one where it is the first. */
export function useMenuFamily(): MenuFamily {
  const family = inject<MenuFamily | null>(FAMILY, null) ?? createMenuFamily()
  provide(FAMILY, family)
  return family
}
