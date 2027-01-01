import type { Component } from 'vue'

/** What a row that holds a value shows; `valueDetail` is a quieter line under the value. */
export interface ValueRowProps {
  title: string
  icon?: Component
  detail?: string
  value?: string
  valueDetail?: string
  isStatic?: boolean
  isChoice?: boolean
  isMono?: boolean
  isDetailWrapped?: boolean
  isBusy?: boolean
  busyLabel?: string
}
