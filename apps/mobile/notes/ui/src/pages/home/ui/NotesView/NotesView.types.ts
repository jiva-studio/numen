import type { VaultFile } from '@/entities/file'

/** What the list of the files of a vault is drawn from. */
export interface NotesViewProps {
  readonly files: readonly VaultFile[]
  readonly recent: readonly string[]
  readonly fresh: string
  readonly query: string
  readonly textPaths: readonly string[]
  readonly downloading: string
  readonly newTitle: string
}
