/** A value the tab recomputes as its file changes, as the editor it draws reads it. */
export interface Recomputed<T> {
  readonly value: T
}
