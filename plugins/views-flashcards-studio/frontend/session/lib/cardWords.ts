/** Interface copy of the line that says where in the session a card is. */
// Stryker disable StringLiteral: interface copy that code never compares
export const WORDS = {
  /** The mark on a card shown for the first time. */
  newCard: 'new',
  undo: 'Undo',
  read: 'Read',
  ask: 'Ask',
  leave: 'Leave',
  showAnswer: 'Show the answer',
  /** How many cards remain, this one included. */
  left: (count: number) => `${count} left`,
}
