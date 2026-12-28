import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { findGuideDifferences, readFieldNames, readFieldPoints, readGoConstant, readGoList } from './check.mjs'

const listSymbols = (findings) => findings.map((one) => one.symbol)

describe('the names of a manifest field in the guide and in the manifest reader', () => {
  it('passes equal lists', () => {
    assert.deepEqual(findGuideDifferences('permissions', ['vault:read', 'link:open'], ['link:open', 'vault:read']), [])
  })

  it('fails a name only the guide lists and a name the guide leaves out', () => {
    assert.deepEqual(listSymbols(findGuideDifferences('permissions', ['vault:read', 'root'], ['vault:read', 'index:read'])), [
      'permissions lists root, which the manifest reader refuses',
      'permissions leaves out index:read',
    ])
  })
})

describe('the guide', () => {
  const guide = [
    '- **`permissions`**: Whitelisted: `vault:read` and `index:read`. Any other value, such as `root`, is rejected.',
    '- **`capabilities`**: Resolved by the host (`tools`, `search.source`).',
    '- **`activationEvents`**: Each `{ "event", "when" }`:',
    '  - `onIndexChanged` (delivered as `onIndexChanged:<vault id>`)',
    '  - `onFilesChanged` (after a write)',
    '- **`settings`**: Rows:',
    '  - `boolean`',
  ].join('\n')

  it('is read up to the end of a list', () => {
    assert.deepEqual(readFieldNames(guide, 'permissions', 'Any other value'), ['vault:read', 'index:read'])
    assert.deepEqual(readFieldNames(guide, 'capabilities'), ['tools', 'search.source'])
  })

  it('gives the first name of each point below a field, and none of the next field', () => {
    assert.deepEqual(readFieldPoints(guide, 'activationEvents'), ['onIndexChanged', 'onFilesChanged'])
  })

  it('gives no name for a field it does not describe', () => {
    assert.deepEqual(readFieldNames(guide, 'targets'), [])
    assert.deepEqual(readFieldPoints(guide, 'targets'), [])
  })
})

describe('the manifest reader', () => {
  const source = [
    'const EventChanged = "onIndexChanged"',
    '',
    'func ListEvents() []string {',
    '\treturn []string{EventChanged, "onFilesChanged"}',
    '}',
    '',
    'func ListTools() []string {',
    '\treturn []string{',
    '\t\t"tools",',
    '\t\t"vault.provider",',
    '\t}',
    '}',
    '',
  ].join('\n')

  it('gives the texts of a list and the values of its constants', () => {
    assert.deepEqual(readGoList(source, 'ListEvents'), ['onIndexChanged', 'onFilesChanged'])
    assert.deepEqual(readGoList(source, 'ListTools'), ['tools', 'vault.provider'])
  })

  it('fails for a function or a constant it does not declare', () => {
    assert.throws(() => readGoList(source, 'ListOther'), /declares no function ListOther/)
    assert.throws(() => readGoConstant(source, 'EventOther'), /declares no text constant EventOther/)
  })
})
