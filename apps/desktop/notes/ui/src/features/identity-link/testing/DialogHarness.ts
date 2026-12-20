import { defineComponent, h, onBeforeUnmount, type PropType } from 'vue'
import type { ScannerCamera } from '@numen/ui'
import type { AccountPlugin } from '@/entities/identity'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { createHostLink } from '../model/createHostLink'
import { createJoinLink } from '../model/createJoinLink'
import type { LinkCalls } from '../lib/types'
import JoinDialog from '../ui/link-dialog/JoinDialog.vue'
import LinkDialog from '../ui/link-dialog/LinkDialog.vue'

/** The dialog of a new device with the link behind it, as a page makes them. */
export const JoinHarness = defineComponent({
  name: 'JoinHarness',
  props: {
    calls: { type: Object as PropType<LinkCalls>, required: true },
    camera: { type: Function as PropType<ScannerCamera>, default: undefined },
    stallMs: { type: Number, default: undefined },
  },
  emits: ['close', 'linked'],
  setup(props, { emit }) {
    const join = createJoinLink({
      getCalls: () => props.calls,
      onLinked: () => emit('linked'),
      ...(props.stallMs === undefined ? {} : { stallMs: props.stallMs }),
    })
    onBeforeUnmount(join.dispose)
    return () =>
      h(JoinDialog, {
        state: join.state.value,
        ...(props.camera === undefined ? {} : { camera: props.camera }),
        onChange: join.setText,
        onScanned: join.scan,
        onExtra: join.pressExtra,
        onSubmit: join.submit,
        onDecline: join.decline,
        onClose: () => emit('close'),
      })
  },
})

/** The dialog of a device that has the account with the link behind it, as a page makes them. */
export const HostHarness = defineComponent({
  name: 'HostHarness',
  props: {
    calls: { type: Object as PropType<LinkCalls>, required: true },
    writeMessage: { type: Function as PropType<MessageWriter>, default: undefined },
    stallMs: { type: Number, default: undefined },
    account: { type: Object as PropType<AccountPlugin>, default: undefined },
  },
  emits: ['close'],
  setup(props, { emit }) {
    const host = createHostLink({
      getCalls: () => props.calls,
      writeMessage: props.writeMessage ?? (() => undefined),
      ...(props.stallMs === undefined ? {} : { stallMs: props.stallMs }),
    })
    onBeforeUnmount(host.dispose)
    return () =>
      h(LinkDialog, {
        state: host.state.value,
        ...(props.account === undefined ? {} : { account: props.account }),
        onExtra: host.copy,
        onSubmit: host.submit,
        onDecline: host.decline,
        onClose: () => emit('close'),
      })
  },
})
