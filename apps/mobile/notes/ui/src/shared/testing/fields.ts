/**
 * Typing into a field and ticking a box the way a person does, whether the page draws a native control or an Ionic one
 * (which reports its value through `ionInput` and `ionChange`).
 */
import type { DOMWrapper } from '@vue/test-utils'

export async function enterText(field: Omit<DOMWrapper<Element>, 'exists'>, text: string): Promise<void> {
  const element = field.element
  if (element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement) {
    await field.setValue(text)
    return
  }
  ;(element as Element & { value: string }).value = text
  element.dispatchEvent(new CustomEvent('ionInput', { detail: { value: text }, bubbles: true }))
}

export async function tick(box: Omit<DOMWrapper<Element>, 'exists'>): Promise<void> {
  const element = box.element
  if (element instanceof HTMLInputElement) {
    await box.setValue(true)
    return
  }
  ;(element as Element & { checked: boolean }).checked = true
  element.dispatchEvent(new CustomEvent('ionChange', { detail: { checked: true }, bubbles: true }))
}
