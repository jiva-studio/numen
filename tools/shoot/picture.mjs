/** Whether two pictures show the same thing, compared by their pixels. */

/** The side of a compared square, in pixels of the picture. */
const SQUARE = 16

/**
 * How far the pixels of a square may differ on average, of 255. Chrome smooths the edges of glyphs and
 * lines in more than one way from run to run, which comes to 3.3 at most. A missing icon comes to more
 * than 30, and a background changed by 6 levels to 6.
 */
const TOLERANCE = 5

const isSameSize = (left, right) =>
  left.info.width === right.info.width &&
  left.info.height === right.info.height &&
  left.info.channels === right.info.channels

/** Compares two pictures `sharp` has decoded into `data` and `info`. */
export const isSameDrawing = (left, right) => {
  if (!isSameSize(left, right)) return false
  if (left.data.equals(right.data)) return true
  const { width, height, channels } = left.info
  for (let top = 0; top < height; top += SQUARE) {
    for (let start = 0; start < width; start += SQUARE) {
      const bottom = Math.min(top + SQUARE, height)
      const end = Math.min(start + SQUARE, width)
      for (let channel = 0; channel < channels; channel += 1) {
        let difference = 0
        for (let y = top; y < bottom; y += 1) {
          for (let x = start; x < end; x += 1) {
            const at = (y * width + x) * channels + channel
            difference += Math.abs(left.data[at] - right.data[at])
          }
        }
        if (difference > TOLERANCE * SQUARE * SQUARE) return false
      }
    }
  }
  return true
}
