import { browserClock } from '@numen/ui'

/** Wait for the reader to finish drawing its columns and moving its pages. */
export async function waitForPageLayout(
  area: HTMLElement,
  paper: HTMLElement,
  frames: number,
  timeout: number,
) {
  await document.fonts.ready
  let revision = 0
  const onLayoutChange = () => {
    revision += 1
  }
  const content = new MutationObserver(onLayoutChange)
  const size = new ResizeObserver(onLayoutChange)
  content.observe(area, { attributes: true, childList: true, subtree: true })
  size.observe(area)
  size.observe(paper)
  const deadline = browserClock.now() + timeout
  try {
    let stable = 0
    while (stable < frames) {
      if (browserClock.now() > deadline) throw new Error('the page layout did not settle')
      const before = revision
      await waitForFrame()
      stable = before === revision ? stable + 1 : 0
    }
  } finally {
    size.disconnect()
    content.disconnect()
  }
}

/** The area the reader draws its columns in. */
export const getArea = (canvasElement: HTMLElement) =>
  canvasElement.querySelector('.book__area') as HTMLElement

/** The first page the reader draws. */
export const getPaper = (canvasElement: HTMLElement) =>
  canvasElement.querySelector('.book__paper') as HTMLElement

/** The offset in front, as the harness of the story keeps it in `data-front`. */
export const getFrontOffset = (canvasElement: HTMLElement) =>
  Number(canvasElement.querySelector('[data-front]')?.getAttribute('data-front'))

export const waitForFrame = () =>
  new Promise<void>((resolve) => browserClock.schedule(() => resolve()))

/** Whether the reader occupies the given point on screen. */
export function isOnPage(area: HTMLElement, x: number, y: number): boolean {
  return area.contains(area.ownerDocument.elementFromPoint(x, y))
}
