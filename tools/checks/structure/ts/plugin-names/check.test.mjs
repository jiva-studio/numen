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
  const findOutsidePlugins = (sources) => findPluginNames(sources, names, new Map())

  it('fails a literal equal to a coined name, in Go, TypeScript and a template alike', () => {
    const found = findOutsidePlugins([
      { file: 'libs/core/kernel/domain/searchquery/kind.go', literals: [{ line: 37, value: 'application/pdf' }, { line: 12, value: 'pdf' }] },
      { file: 'apps/desktop/notes/ui/src/entities/tab/model/kinds.ts', literals: [{ line: 3, value: 'reader:reader-pdf' }, { line: 4, value: 'note' }] },
      { file: 'libs/ui/workbench/src/features/x/ui/X.vue', literals: [{ line: 9, value: 'md.numen.notes' }, { line: 10, value: 'card-model ' }] },
    ])
    assert.deepEqual(
      found.map((one) => `${one.file}:${one.line} ${one.symbol}`),
      [
        'libs/core/kernel/domain/searchquery/kind.go:37 "application/pdf" is the md.numen.readers.pdf reader content type',
        'apps/desktop/notes/ui/src/entities/tab/model/kinds.ts:3 "reader:reader-pdf" is the md.numen.readers.pdf tab kind',
        'libs/ui/workbench/src/features/x/ui/X.vue:9 "md.numen.notes" is the md.numen.notes plugin id',
      ],
    )
  })

  it('allows the id of a plugin in a contract package of either SDK', () => {
    const literals = [{ line: 7, value: 'md.numen.notes' }]
    const files = ['libs/plugin/sdk-go/contracts/shelf/shelf.go', 'libs/plugin/sdk-ts/src/contracts/shelf/names.ts']

    assert.deepEqual(findOutsidePlugins(files.map((file) => ({ file, literals }))), [])
  })

  it('fails every other coined name in a contract package', () => {
    const coined = [...names.keys()].filter((name) => !['md.numen.readers.pdf', 'md.numen.notes', 'md.numen.views.flashcards.studio'].includes(name))
    const literals = coined.map((value, index) => ({ line: index + 1, value }))

    const found = findOutsidePlugins([{ file: 'libs/plugin/sdk-ts/src/contracts/shelf/names.ts', literals }])

    assert.ok(coined.includes('md.numen.views.flashcards.studio.deck') && coined.includes('deck.create'))
    assert.equal(found.length, coined.length)
  })

  it('fails the id of a plugin in the rest of the SDKs, the core, the windows and the UI libraries', () => {
    const files = [
      'libs/plugin/sdk-go/host/shelf.go',
      'libs/plugin/sdk-go/contracts/shelf.go',
      'libs/plugin/sdk-go/contractshelf/shelf.go',
      'libs/plugin/sdk-ts/src/views.ts',
      'libs/plugin/sdk-ts/src/contracts/index.ts',
      'libs/core/kernel/contracts/shelf/shelf.go',
      'apps/desktop/notes/ui/src/contracts/shelf/names.ts',
      'libs/ui/components/src/contracts/shelf/names.ts',
    ]
    const literals = [{ line: 7, value: 'md.numen.notes' }]

    assert.deepEqual(findOutsidePlugins(files.map((file) => ({ file, literals }))).map((one) => one.file), files)
  })

  it('fails an id with a suffix in the core, a window and a contract package', () => {
    const files = ['libs/core/kernel/usecase/x/x.go', 'apps/mobile/notes/ui/src/app/start.ts', 'libs/plugin/sdk-ts/src/contracts/shelf/names.ts']
    const literals = [{ line: 7, value: 'md.numen.notes/limit' }]

    assert.deepEqual(
      findOutsidePlugins(files.map((file) => ({ file, literals }))).map((one) => `${one.file}:${one.line} ${one.symbol}`),
      files.map((file) => `${file}:7 "md.numen.notes/limit" starts with the md.numen.notes plugin id`),
    )
  })

  it('passes a text that only goes on from the letters of an id, or holds the id further on', () => {
    const literals = ['md.numen.notesbook', 'md.numen.notes2', 'md.numen', 'package=md.numen.notes'].map((value) => ({ line: 7, value }))

    assert.deepEqual(findOutsidePlugins([{ file: 'libs/core/kernel/usecase/x/x.go', literals }]), [])
  })
})

describe('the id of a plugin in a plugin', () => {
  const chat = 'md.numen.agents.chat'
  const history = 'md.numen.agents.chat.history'
  const names = listCoinedNames([...manifests, { document: { id: chat } }, { document: { id: history } }])
  const idsByFolder = new Map([
    ['agents-chat', chat],
    ['agents-chat-history', history],
  ])
  const findSymbols = (file, values) =>
    findPluginNames([{ file, literals: values.map((value) => ({ line: 3, value })) }], names, idsByFolder).map((one) => one.symbol)

  it('passes the id of the plugin itself, alone and with a suffix', () => {
    assert.deepEqual(findSymbols('plugins/agents-chat/backend/api/api.go', [chat, `${chat}/send`, `${chat}.draft`, `${chat}:tab`]), [])
    assert.deepEqual(findSymbols('plugins/agents-chat-history/frontend/api/call.ts', [history, `${history}/ListChats`]), [])
  })

  it('fails the id of another plugin, alone and with a suffix', () => {
    assert.deepEqual(findSymbols('plugins/agents-chat/frontend/ui/Chat.vue', ['md.numen.notes', 'md.numen.notes/open']), [
      '"md.numen.notes" is the md.numen.notes plugin id',
      '"md.numen.notes/open" starts with the md.numen.notes plugin id',
    ])
  })

  it('reads the longest id where one id goes on from another', () => {
    assert.deepEqual(findSymbols('plugins/agents-chat/backend/api/api.go', [history, `${history}/ListChats`]), [
      `"${history}" is the ${history} plugin id`,
      `"${history}/ListChats" starts with the ${history} plugin id`,
    ])
    assert.deepEqual(findSymbols('plugins/agents-chat-history/backend/api/api.go', [chat, `${chat}/send`]), [
      `"${chat}" is the ${chat} plugin id`,
      `"${chat}/send" starts with the ${chat} plugin id`,
    ])
  })

  it('passes the other names a plugin coins, such as the content type of a reader', () => {
    assert.deepEqual(findSymbols('plugins/agents-chat/backend/api/api.go', ['application/pdf', 'card-model']), [])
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
