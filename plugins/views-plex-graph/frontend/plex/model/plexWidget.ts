import type { Component } from 'vue'

/** A view a plugin places over, under or across the nodes, drawn with each node and given the path of its note. */
export interface PlexWidget {
  readonly key: string
  readonly component: Component
}
