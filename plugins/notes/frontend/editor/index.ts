/** The live Markdown editor of notes. */
export { default as Editor } from './ui/Editor.vue'
export { createProseExtension, selectSyntax } from './lib/config/prose'
export { createHandlers } from './model/live/handlers'
export { releaseWidgetFocus } from './model/live/registeredWidget'
