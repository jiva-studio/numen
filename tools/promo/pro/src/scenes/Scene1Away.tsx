import type React from 'react'
import { Accent, Caption } from '../components/Caption'
import { Screen } from '../components/Screen'
import { Stage } from '../components/Stage'

/** The note on the computer, and the idea that comes away from it. */
export const Scene1Away: React.FC = () => (
  <Stage direction="column" gap={44}>
    <Caption>
      Your notes are here. The idea comes <Accent>somewhere else.</Accent>
    </Caption>
    <Screen name="mac-alone" device="window" width={1390} />
  </Stage>
)
