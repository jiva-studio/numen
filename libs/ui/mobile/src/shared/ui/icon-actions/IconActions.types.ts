import type { Component } from 'vue'

/** An action drawn as an icon alone: `text` is its name for a screen reader. `isMarked` is set on one that keeps a state. */
export interface IconAction {
  readonly id: string
  readonly text: string
  readonly icon: Component
  readonly isMarked?: boolean
}
