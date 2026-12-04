/** A key press as far as this module reads it. */
interface Press {
  readonly isComposing: boolean
  readonly keyCode: number
}

/**
 * Whether the key press belongs to an input method composition, so the input method handles it. WebKit sends the
 * keydown that ends a composition with isComposing false and keyCode 229.
 */
export const isComposingKey = (press: Press): boolean =>
  press.isComposing || press.keyCode === 229
