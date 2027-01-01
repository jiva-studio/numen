export interface LinkFieldProps {
  label: string
  modelValue: string
  problem?: string
  isReadonly?: boolean
  isMono?: boolean
  isLabelHidden?: boolean
  inputmode?: 'numeric' | 'text'
  maxlength?: number
}
