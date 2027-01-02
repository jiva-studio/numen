import { markdown } from '@codemirror/lang-markdown'
import { syntaxTree } from '@codemirror/language'
import { StateField, type EditorState } from '@codemirror/state'
import { Decoration, EditorView, type DecorationSet } from '@codemirror/view'
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { tableExtension } from '../../index'

const source = `| Word | Kind | Written |
|:-----|:----:|--------:|
| Entropy | parent | 1865 |
| Temperature | child | 1848 |
`

function drawTable(state: EditorState): DecorationSet {
  const handler = tableExtension.widgets?.[0]
  const node = handler && syntaxTree(state).topNode.getChild(handler.node)
  if (!handler || !node) return Decoration.none
  const widget = handler.create(state, node)
  return Decoration.set([Decoration.replace({ widget, block: true }).range(node.from, node.to)])
}

const table = StateField.define<DecorationSet>({
  create: drawTable,
  update: (_, transaction) => drawTable(transaction.state),
  provide: (field) => EditorView.decorations.from(field),
})

/** Mounts the registered table in a CodeMirror document for the browser stories. */
export function renderTable() {
  return {
    setup() {
      const host = ref<HTMLElement>()
      const text = ref(source)
      let view: EditorView | undefined
      onMounted(() => {
        if (!host.value) return
        view = new EditorView({
          parent: host.value,
          doc: source,
          extensions: [
            markdown({ extensions: tableExtension.syntax ?? [] }),
            EditorView.contentAttributes.of({ 'aria-label': 'Markdown' }),
            tableExtension.extension ?? [],
            table,
            EditorView.updateListener.of((update) => {
              if (update.docChanged) text.value = update.state.doc.toString()
            }),
          ],
        })
      })
      onBeforeUnmount(() => view?.destroy())
      return { host, text }
    },
    template: `
      <div class="h-screen bg-surface text-ink">
        <div ref="host" />
        <pre data-source class="sr-only">{{ text }}</pre>
      </div>
    `,
  }
}
