/** What the stories of the cards and the card models share: awkward names and a query that fails on a missing element. */

/** A name with nothing in it to break at. */
export const UNBROKEN =
  'supercalifragilisticexpialidociousandthensomemoreofitwithnothingtobreakatanywhere'

export const createFieldNames = (count: number): readonly string[] =>
  Array.from({ length: count }, (_, index) => `Field ${index + 1}`)

export const getElement = (canvas: HTMLElement, selector: string): HTMLElement => {
  const element = canvas.querySelector<HTMLElement>(selector)
  if (!element) throw new Error(`nothing matching ${selector}`)
  return element
}
