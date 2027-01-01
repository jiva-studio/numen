/** The keys of the window: the keybindings the plugins declare, and the listener of the keyboard. */
export { createAppKeyRunner, createKeyHandler } from './model/createKeyHandler'
export { syncKeybindings } from './model/syncKeybindings'
export { useAppHotkeys } from './model/useAppHotkeys'
export { createShortcutSettings, type ShortcutSettings } from './model/createShortcutSettings'
export { default as ShortcutsPage } from './ui/ShortcutsPage/ShortcutsPage.vue'
