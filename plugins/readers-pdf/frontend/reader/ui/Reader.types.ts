import type { Paint } from '@numen/ui'
import type { Page, ReaderWords, Rect } from '../lib/strip'
import type { Fit } from '../../types'

export interface ReaderProps {
  pages?: readonly Page[]
  at?: number
  getPicture?: (page: number) => string
  getHighlights?: (page: number) => readonly Rect[]
  getOtherHighlights?: (page: number) => readonly Rect[]
  words?: ReaderWords
  undrawn?: string
  paint?: Paint
  fit?: Fit
}
