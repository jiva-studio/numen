import type { Component } from 'vue'

/** One kind of data the permission is for, its icon, and who receives it. */
export interface PermissionRow {
  readonly icon: Component
  readonly data: string
  readonly receiver: string
}

/** What a permission card says: its question, why it is asked, the data by kind, and the names of its buttons. */
export interface PermissionCardProps {
  readonly title: string
  readonly text: string
  readonly rows: readonly PermissionRow[]
  readonly policyLabel: string
  readonly refuseLabel: string
  readonly allowLabel: string
}
