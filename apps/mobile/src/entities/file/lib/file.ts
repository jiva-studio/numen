import type { Result } from '@numen/result'

/** A file or folder of a listing. An absent file is listed and its bytes are not on the phone. */
export interface FileRow {
  readonly path: string
  readonly name: string
  readonly isFolder: boolean
  readonly isAbsent: boolean
}

/** The calls of the file service, in the window's own types. */
export interface FileApi {
  /** The files and folders of a folder; the empty path is the root of the vault. */
  listFiles(folder: string): Promise<readonly FileRow[]>
  /** Downloads an absent file; the failure says why in the words the person reads. */
  fetchFile(path: string): Promise<Result<null>>
  /** Turns a downloaded file back to an absent one; a file with changes that are not sent stays. */
  dropDownload(path: string): Promise<Result<null>>
}
