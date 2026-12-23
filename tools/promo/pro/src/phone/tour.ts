import { FPS } from '../theme'
import tour from './tour.json'

interface Mark {
  readonly name: string
  readonly at: number
}

const marks: readonly Mark[] = tour.marks

export const getMarks = (name: string) => marks.filter((mark) => mark.name === name)

export const getMark = (name: string, index = 0): Mark => {
  const mark = getMarks(name).at(index)
  if (!mark) throw new Error(`no mark ${name} ${index}`)
  return mark
}

/** The first mark `name` after a moment. */
export const getMarkAfter = (name: string, at: number): Mark => {
  const mark = getMarks(name).find((next) => next.at > at)
  if (!mark) throw new Error(`no mark ${name} after ${at}`)
  return mark
}

export const END = getMark('end').at
export const OUTRO = 2.7
export const CROSSING = 0.45

export const TOUR_FRAMES = Math.round((END + OUTRO) * FPS)
