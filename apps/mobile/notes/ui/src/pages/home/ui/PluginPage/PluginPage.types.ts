import type { Component } from 'vue'

/** A plugin tab drawn as a page: the component of its kind and the state of the tab. */
export interface OpenPluginPage {
  readonly pane: Component
  readonly state: object
}

export interface PluginPageProps {
  readonly page: OpenPluginPage | null
}
