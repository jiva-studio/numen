/** The command palette: the list a window offers, and the keystrokes on it. */
export { default as Palette } from './ui/Palette.vue'
export { getCommandKeyChord } from './lib/keys'
export type { ActionWords } from './lib/actions'
export type { PaletteWords } from './ui/Palette.types'
export type { PaletteGroup, PaletteItem } from './lib/item'
export type { PaletteMultiProps } from './lib/multi'
