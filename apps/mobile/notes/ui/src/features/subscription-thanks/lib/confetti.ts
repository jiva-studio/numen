/**
 * The flight of confetti as keyframes of transforms, computed ahead for a box of a given size. The same seed gives the
 * same flight. Each piece is thrown from one point, is slowed by the air, falls and shrinks to nothing.
 */

const CONFETTI_COLORS = ['accent', 'parent', 'child', 'jump', 'sibling', 'reference'] as const
const CONFETTI_SHAPES = ['strip', 'pill', 'dot'] as const

/** `x` and `y` are parts of the box; `spread` is the angle to each side of straight up, in degrees. */
export interface ConfettiFlight {
  readonly x: number
  readonly y: number
  readonly spread: number
  readonly speed: number
}

export interface ConfettiBox {
  readonly width: number
  readonly height: number
}

export interface ConfettiPiece {
  readonly id: number
  readonly color: (typeof CONFETTI_COLORS)[number]
  readonly shape: (typeof CONFETTI_SHAPES)[number]
  readonly delay: number
  readonly duration: number
  readonly transforms: readonly string[]
}

interface Turn {
  readonly x: number
  readonly y: number
  readonly scale: number
}

type Random = () => number
type Path = (part: number) => Turn

const PIECE_COUNT = 72
const STEP_COUNT = 16
/** The air takes this part of the speed in a second, and the pull is in pixels per second squared. */
const DRAG = 3.4
const PULL = 1500

function createRandom(seed: number): Random {
  let state = seed
  return () => {
    state = (state + 0x6d2b79f5) | 0
    let mixed = Math.imul(state ^ (state >>> 15), 1 | state)
    mixed = (mixed + Math.imul(mixed ^ (mixed >>> 7), 61 | mixed)) ^ mixed
    return ((mixed ^ (mixed >>> 14)) >>> 0) / 2 ** 32
  }
}

const pick = <T>(list: readonly [T, ...T[]], random: Random): T =>
  list[Math.floor(random() * list.length)] ?? list[0]

function createPath(
  box: ConfettiBox,
  flight: ConfettiFlight,
  seconds: number,
  random: Random,
): Path {
  const angle = ((random() * 2 - 1) * flight.spread * Math.PI) / 180
  const speed = flight.speed * (0.25 + 0.75 * random())
  return (part) => {
    const time = part * seconds
    const reach = (1 - Math.exp(-DRAG * time)) / DRAG
    return {
      x: flight.x * box.width + Math.sin(angle) * speed * reach,
      y: flight.y * box.height - Math.cos(angle) * speed * reach + (PULL / DRAG) * (time - reach),
      scale: Math.min(1, part * 12, (1 - part) * 4),
    }
  }
}

function createTransforms(path: Path, random: Random): readonly string[] {
  const turn = random() * 360
  const spin = (random() - 0.5) * 540
  const flips = 360 + random() * 900
  return Array.from({ length: STEP_COUNT + 1 }, (_, step) => {
    const part = step / STEP_COUNT
    const { x, y, scale } = path(part)
    return [
      `translate3d(${x.toFixed(1)}px, ${y.toFixed(1)}px, 0)`,
      `rotate(${(turn + spin * part).toFixed(1)}deg)`,
      `rotateX(${(flips * part).toFixed(1)}deg)`,
      `scale(${scale.toFixed(3)})`,
    ].join(' ')
  })
}

export function createConfetti(
  flight: ConfettiFlight,
  box: ConfettiBox,
  seed: number,
): readonly ConfettiPiece[] {
  const random = createRandom(seed)
  return Array.from({ length: PIECE_COUNT }, (_, id) => {
    const delay = random() * 90
    const duration = 1600 + random() * 500
    const path = createPath(box, flight, duration / 1000, random)
    return {
      id,
      color: pick(CONFETTI_COLORS, random),
      shape: pick(CONFETTI_SHAPES, random),
      delay,
      duration,
      transforms: createTransforms(path, random),
    }
  })
}
