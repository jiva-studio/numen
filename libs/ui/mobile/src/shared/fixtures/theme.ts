/** The globals a story is drawn with in the dark, and the check that it was. */
import { expect } from 'storybook/test'

export const DARK = { theme: 'dark' } as const

/** Fails unless the page holding the story is drawn with the dark tokens. */
export async function expectDark(canvas: HTMLElement): Promise<void> {
  await expect(canvas.ownerDocument.documentElement.dataset['theme']).toBe('dark')
}
