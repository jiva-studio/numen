/** One segment: its words and, where it has one, a short badge after them, such as the saving of a period. */
export interface Segment {
  readonly id: string
  readonly text: string
  readonly badge?: string
}
