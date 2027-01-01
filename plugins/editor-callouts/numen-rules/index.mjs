// The component and discipline rules of the numen ESLint plugin. The folder imports nothing outside
// itself, so plugins/.example/numen-rules/ is a byte-identical copy of it.

import { maxComposableReturnProperties } from './composable-return.mjs'
import { pureSegment } from './pure-segment.mjs'
import {
  enforceVueReactivityInComposable,
  noCommentOnlyCatch,
  noDoubleTypeAssertion,
  thinComputed,
} from './script-rules.mjs'
import { noMockOfSubjectSlice, noStyleDeclarationRead } from './testing-rules.mjs'
import {
  booleanPropNaming,
  maxInlineProps,
  maxScriptLines,
  vueScriptSections,
} from './vue-script.mjs'
import { handlerNaming, noLiteralText } from './vue-template.mjs'

export default {
  rules: {
    'max-inline-props': maxInlineProps,
    'vue-script-sections': vueScriptSections,
    'max-script-lines': maxScriptLines,
    'boolean-prop-naming': booleanPropNaming,
    'handler-naming': handlerNaming,
    'no-literal-text': noLiteralText,
    'no-mock-of-subject-slice': noMockOfSubjectSlice,
    'max-composable-return-properties': maxComposableReturnProperties,
    'enforce-vue-reactivity-in-composable': enforceVueReactivityInComposable,
    'no-style-declaration-read': noStyleDeclarationRead,
    'pure-segment': pureSegment,
    'no-comment-only-catch': noCommentOnlyCatch,
    'no-double-type-assertion': noDoubleTypeAssertion,
    'thin-computed': thinComputed,
  },
}
