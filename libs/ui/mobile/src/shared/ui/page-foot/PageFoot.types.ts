import type { Component } from 'vue'
import type { FloatingTone } from '../floating-button/FloatingButton.types'

/**
 * An action of the page in front: a pill with its text, or a round button named by its label when it has none. The
 * action the page asks for is a pill in the positive tone with its text alone; the others are glass.
 */
export interface FootAction {
  readonly id: string
  readonly label: string
  readonly icon?: Component
  readonly text?: string
  readonly tone?: FloatingTone
}
