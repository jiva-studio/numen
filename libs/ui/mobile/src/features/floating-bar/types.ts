import type { Component } from 'vue'
import type { Hue } from '@/shared/ui/initial-avatar'

/** One view the capsule switches between: an icon, named by its label. */
export interface BarView {
  readonly id: string
  readonly label: string
  readonly icon: Component
}

/** The avatar at the start of the capsule: an initial on a hue, named by its label. */
export interface BarAvatar {
  readonly initial: string
  readonly hue: Hue
  readonly label: string
}
