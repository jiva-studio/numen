/** What a confirmation dialog is given; see ConfirmDialog for how each part is drawn. */
export interface ConfirmDialogProps {
  text?: string
  label: string
  closeLabel: string
  confirmText: string
  cancelText: string
  tone?: 'danger' | 'default'
  secondaryText?: string
}
