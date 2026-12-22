import type React from 'react'
import { Accent, Caption } from '../components/Caption'
import { Screen, type Box } from '../components/Screen'
import { Stage } from '../components/Stage'

/** The line the agent added, in the pixels of each screen. */
const ON_THE_PHONE: Box = { x: 34, y: 679, width: 170, height: 28 }
const ON_THE_COMPUTER: Box = { x: 302, y: 374, width: 154, height: 26 }

const Words: React.FC = () => (
  <>
    Changed on the phone. <Accent>Already on the computer.</Accent>
  </>
)

const Phone: React.FC<{ readonly width: number }> = ({ width }) => (
  <Screen name="phone-note" device="phone" width={width} mark={ON_THE_PHONE} />
)

const Computer: React.FC<{ readonly width: number }> = ({ width }) => (
  <Screen
    name="mac-entropy-changed"
    device="window"
    width={width}
    delay={24}
    mark={ON_THE_COMPUTER}
  />
)

/** The phone and the window as high as the frame allows, the caption above them. */
const Equal: React.FC = () => (
  <Stage direction="column" gap={44}>
    <Caption>
      <Words />
    </Caption>
    <div style={{ display: 'flex', alignItems: 'center', gap: 56 }}>
      <Phone width={410} />
      <Computer width={1310} />
    </div>
  </Stage>
)

/** The window large, the phone beside it standing on the same line. */
const WindowFirst: React.FC = () => (
  <Stage direction="column" gap={44}>
    <Caption>
      <Words />
    </Caption>
    <div style={{ display: 'flex', alignItems: 'flex-end', gap: 44 }}>
      <Computer width={1420} />
      <Phone width={330} />
    </div>
  </Stage>
)

/** The phone at the full height of the frame, the caption over the window. */
const PhoneFirst: React.FC = () => (
  <Stage gap={80}>
    <Phone width={466} />
    <div style={{ display: 'flex', flexDirection: 'column', gap: 52, width: 1180 }}>
      <Caption align="left" size={72}>
        Changed on the phone.
        <br />
        <Accent>Already on the computer.</Accent>
      </Caption>
      <Computer width={1180} />
    </div>
  </Stage>
)

const LAYOUTS = { equal: Equal, windowFirst: WindowFirst, phoneFirst: PhoneFirst } as const

export type ArrivesLayout = keyof typeof LAYOUTS

/** The changed note on the phone and on the computer at once. */
export const Scene4Arrives: React.FC<{ readonly layout: ArrivesLayout }> = ({ layout }) => {
  const Layout = LAYOUTS[layout]
  return <Layout />
}
