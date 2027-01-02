export { createFileApi } from './api/files'
export { createPhoneVaultAttachments } from './api/attachments'
export {
  createVaultFile,
  getFileTitle,
  type FileApi,
  type CollectionHit,
  type SearchScope,
  type SourceHits,
  type SearchExcerpt,
  type TextSearchHits,
  type TextSearchMode,
  type VaultFile,
} from './lib/file'
export { findNamedFiles } from './lib/namedFiles'
export { getEntryIcon } from './model/entryIcon'
export { useFileDate } from './model/useFileDate'
