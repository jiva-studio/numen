import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { findPluginNames, isCoinedName, isGoTestSupport, listCoinedNames, readTemplateLiterals } from './check.mjs'

const manifests = [
  {
    document: {
      id: 'md.numen.readers.pdf',
      contributes: {
        tabKinds: [{ kind: 'reader:reader-pdf' }],
        readers: [{ id: 'reader-pdf', contentTypes: ['application/pdf'] }],
        textKinds: [{ kind: 'page-text' }],
      },
    },
  },
  { document: { id: 'md.numen.notes', contributes: { tabKinds: [{ kind: 'note' }] } } },
  {
    document: {
      id: 'md.numen.views.flashcards.studio',
      contributes: {
        noteTypes: [{ type: 'card-model' }, { type: 'deck' }],
        commands: [{ id: 'deck.create' }],
        connectionTypes: [{ id: 'claude-code' }],
        themes: [{ id: 'tokyo-night' }],
        slotPoints: [{ slot: 'plexGraph.node' }, { slot: 'titleBar.status' }],
        viewCapabilities: ['md.numen.views.flashcards.studio.deck', 'note-editor'],
      },
    },
  },
]

describe('the names a plugin coins', () => {
  it('reads the id and contributed names of every manifest, skipping application-owned slots and view capabilities', () => {
    assert.deepEqual([...listCoinedNames(manifests, new Set(['titleBar.status'])).keys()], [
      'md.numen.readers.pdf',
      'reader:reader-pdf',
      'reader-pdf',
      'application/pdf',
      'page-text',
      'md.numen.notes',
      'md.numen.views.flashcards.studio',
      'card-model',
      'deck.create',
      'claude-code',
      'tokyo-night',
      'plexGraph.node',
      'md.numen.views.flashcards.studio.deck',
    ])
  })

  it('takes a name with a character other than a letter as coined, and a plain word as a word of the product', () => {
    assert.deepEqual(['note', 'files', 'reader:text', 'saved-search', 'audio/mpeg', 'flashcards.review'].filter(isCoinedName), ['reader:text', 'saved-search', 'audio/mpeg', 'flashcards.review'])
  })
})

describe('a plugin name in the core, a window or a UI library', () => {
  const names = listCoinedNames(manifests)

  it('fails a literal equal to a coined name, in Go, TypeScript and a template alike', () => {
    const found = findPluginNames(
      [
        { file: 'libs/core/kernel/domain/searchquery/kind.go', literals: [{ line: 37, value: 'application/pdf' }, { line: 12, value: 'pdf' }] },
        { file: 'apps/desktop/notes/ui/src/entities/tab/model/kinds.ts', literals: [{ line: 3, value: 'reader:reader-pdf' }, { line: 4, value: 'note' }] },
        { file: 'libs/ui/workbench/src/features/x/ui/X.vue', literals: [{ line: 9, value: 'md.numen.notes' }, { line: 10, value: 'card-model ' }] },
      ],
      names,
    )
    assert.deepEqual(
      found.map((one) => `${one.file}:${one.line} ${one.symbol}`),
      [
        'libs/core/kernel/domain/searchquery/kind.go:37 "application/pdf" is the md.numen.readers.pdf reader content type',
        'apps/desktop/notes/ui/src/entities/tab/model/kinds.ts:3 "reader:reader-pdf" is the md.numen.readers.pdf tab kind',
        'libs/ui/workbench/src/features/x/ui/X.vue:9 "md.numen.notes" is the md.numen.notes plugin id',
      ],
    )
  })
})

describe('the strings of a template', () => {
  it('reads attribute values and the literals of bound expressions and interpolations, and no text', () => {
    const text = [
      '<script setup lang="ts">',
      "const kind = 'note'",
      '</script>',
      '',
      '<template>',
      '  <div data-kind="reader:reader-pdf">',
      "    <Tab :kind=\"open ? 'card-model' : kind\" />",
      "    {{ label('application/pdf') }} md.numen.notes",
      '  </div>',
      '</template>',
      '',
    ].join('\n')
    assert.deepEqual(readTemplateLiterals(text), [
      { line: 6, value: 'reader:reader-pdf' },
      { line: 7, value: 'card-model' },
      { line: 8, value: 'application/pdf' },
    ])
  })
})

describe('the files read', () => {
  it('leaves out the Go test support of the core and reads the rest', () => {
    assert.deepEqual(
      [
        'libs/core/kernel/internal/testsupport/texts.go',
        'libs/core/kernel/internal/adapterlib/wire/wiretest/testkit.go',
        'libs/core/kernel/usecase/connection/modelcalltest/world.go',
        'libs/core/kernel/domain/searchquery/kind.go',
        'apps/desktop/notes/ui/src/testing/a.ts',
      ].filter(isGoTestSupport),
      [
        'libs/core/kernel/internal/testsupport/texts.go',
        'libs/core/kernel/internal/adapterlib/wire/wiretest/testkit.go',
        'libs/core/kernel/usecase/connection/modelcalltest/world.go',
      ],
    )
  })
})
