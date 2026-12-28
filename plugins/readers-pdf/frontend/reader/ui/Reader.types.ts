import type { Paint } from '@numen/ui'
import type { Page, Rect } from '../lib/strip'
import type { Fit } from '../../types'

export interface ReaderProps {
  pages?: readonly Page[]
  at?: number
  getPicture?: (page: number) => string
  getHighlights?: (page: number) => readonly Rect[]
  getOtherHighlights?: (page: number) => readonly Rect[]
  paint?: Paint
  fit?: Fit
}
