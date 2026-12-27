import type { Point } from '../../lib/presets'

/** A point of the curve of a goal, with nothing learned, unless told otherwise. */
export const buildPoint = (overrides: Partial<Point> = {}): Point => ({
  reviews: 0,
  minutes: 0,
  retained: 0,
  due: 0,
  through: 0,
  canLearnEveryCard: true,
  closed: [],
  clears: 0,
  learned: 0,
  short: 0,
  backlog: [],
  ...overrides,
})
