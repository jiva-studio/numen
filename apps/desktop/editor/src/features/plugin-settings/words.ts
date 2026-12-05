/** The words of the fields of the settings of a plugin and of the slots it draws. */
export const WORDS = {
  selectEmpty: 'No choices',
  selectCustom: 'Use custom value',
  /** The slots a plugin draws: what is placed in each, and how a person orders and hides it. */
  slotsShow: (name: string) => `Show ${name}`,
  slotsGrip: (name: string) => `Reorder ${name}`,
  slotsAddSeparator: 'Add separator',
  slotsRemoveSeparator: (position: number, total: number) =>
    total > 1 ? `Remove separator ${position} of ${total}` : 'Remove separator',
  slotsSeparatorGrip: (position: number, total: number) =>
    total > 1 ? `Reorder separator ${position} of ${total}` : 'Reorder separator',
  slotsReset: (title: string) => `Reset ${title} to its default`,
  /** A plugin's setting of type file or folder. */
  pathChoose: 'Choose…',
  pathAdd: 'Add…',
  pathClear: 'Clear',
  /** A plugin's setting of type list. */
  listAdd: 'Add',
  listNew: 'Add an item',
  listRemove: (item: string) => `Remove ${item}`,
  listItemTwice: (item: string) => `${item} is already in the list`,
}
