export interface CardActionProps {
  label: string
  isPrimary?: boolean
  isDisabled?: boolean
  /** Why the action is off: a disabled action with a reason stays focusable and shows the reason as its tooltip. */
  disabledReason?: string
  isDanger?: boolean
  isSecondary?: boolean
  isIconOnly?: boolean
  isMore?: boolean
  isLabelKept?: boolean
  hasMenu?: boolean
}
