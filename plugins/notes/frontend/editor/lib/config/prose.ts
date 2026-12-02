import { markdown } from '@codemirror/lang-markdown'
import type { Extension } from '@codemirror/state'
import { GFM } from '@lezer/markdown'
import { LANGUAGES } from './languages'

/** Markdown, with the code of a fence read in the language the fence names. */
export const createProseExtension = (): Extension =>
  markdown({ extensions: GFM, codeLanguages: LANGUAGES })
