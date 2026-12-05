/**
 * The window events that dismiss an open menu: a primary-button press, a scroll
 * that moves the element that opened the menu, a resize, and Escape.
 *
 * Each of them closes the menu, and the caller decides what closing does. A press
 * on the element that opened the menu is left to that element, so a trigger that
 * toggles closes the menu with its click; a press of another button, such as a
 * right-click, keeps the menu open. A scroll of the document, or of a container
 * that holds the element that opened the menu, closes it; a scroll of any other
 * container leaves the menu where it is. A scroll closes it only once the user
 * has given input since the menu opened; the scroll that opening itself causes
 * does not.
 */
import { onBeforeUnmount } from 'vue'
import type { ShallowRef } from 'vue'
import { isInside, isPrimaryPress } from './outside'
import { MENU_INPUT_EVENTS, createScrollGate } from './scroll'

export interface MenuDismissalState {
  readonly listen: () => void
  readonly release: () => void
}

/** A scroll or resize of the page, which a popover placed against its trigger by CSS follows. */
export function isPageMove(event: Event): boolean {
  return event.type === 'scroll' || event.type === 'resize'
}

function isMovingScroll(event: Event, from: Element | null): boolean {
  const target = event.target
  if (!(target instanceof Element)) return true
  return from !== null && target.contains(from)
}

export function useMenuDismissal(
  menu: Readonly<ShallowRef<HTMLElement | null>>,
  dismiss: () => void,
  isIgnored?: (event: Event) => boolean,
  getFrom?: () => Element | null | undefined,
): MenuDismissalState {
  const dismissOutside = (event: Event): void => {
    if (isIgnored?.(event)) return
    if (isInside(menu.value, event)) return
    if (isInside(getFrom?.() ?? null, event)) return
    dismiss()
  }

  const dismissOutsidePress = (event: Event): void => {
    if (!isPrimaryPress(event)) return
    dismissOutside(event)
  }

  const gate = createScrollGate()

  const dismissOutsideScroll = (event: Event): void => {
    if (!gate.isUserScroll()) return
    if (!isMovingScroll(event, getFrom?.() ?? null)) return
    dismissOutside(event)
  }

  const recordInput = (): void => gate.recordInput()

  const onWindowKey = (event: KeyboardEvent): void => {
    if (event.key !== 'Escape') return
    event.preventDefault()
    dismiss()
  }

  const listen = (): void => {
    window.addEventListener('pointerdown', dismissOutsidePress, true)
    MENU_INPUT_EVENTS.forEach((name) =>
      window.addEventListener(name, recordInput, { capture: true, passive: true }),
    )
    window.addEventListener('scroll', dismissOutsideScroll, true)
    window.addEventListener('resize', dismissOutside)
    window.addEventListener('keydown', onWindowKey)
  }

  const release = (): void => {
    gate.reset()
    window.removeEventListener('pointerdown', dismissOutsidePress, true)
    MENU_INPUT_EVENTS.forEach((name) =>
      window.removeEventListener(name, recordInput, { capture: true }),
    )
    window.removeEventListener('scroll', dismissOutsideScroll, true)
    window.removeEventListener('resize', dismissOutside)
    window.removeEventListener('keydown', onWindowKey)
  }

  // A menu can go while it is still open, and what it left on the window with it.
  onBeforeUnmount(release)

  return { listen, release }
}
