import type { Surrounds } from '../../types'

/** One template as the window holds it: the file's content, under its own identity. */
export interface BufferTemplate {
  readonly id: string
  readonly name: string
  readonly preamble: string
  readonly front: string
  readonly back: string
}

/** A card model as the window holds it: its fields, and its templates under identities. */
export interface BufferCardModel extends Surrounds {
  readonly fields: readonly string[]
  readonly templates: readonly BufferTemplate[]
}
