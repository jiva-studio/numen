import { describe, expect, it } from 'vitest'
import { createConfetti } from './confetti'

const BOX = { width: 400, height: 800 }
const FLIGHT = { x: 0.5, y: 0.25, spread: 150, speed: 1250 }

describe('createConfetti', () => {
  it('starts every piece at the point of the flight and shrinks it to nothing', () => {
    for (const piece of createConfetti(FLIGHT, BOX, 7)) {
      expect(piece.transforms[0]).toContain('translate3d(200.0px, 200.0px, 0)')
      expect(piece.transforms.at(-1)).toContain('scale(0.000)')
    }
  })

  it('repeats the flight of a seed', () => {
    expect(createConfetti(FLIGHT, BOX, 7)).toStrictEqual(createConfetti(FLIGHT, BOX, 7))
    expect(createConfetti(FLIGHT, BOX, 8)).not.toStrictEqual(createConfetti(FLIGHT, BOX, 7))
  })
})
