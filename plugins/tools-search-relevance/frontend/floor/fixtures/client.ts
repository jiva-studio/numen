/** An invented relevance service for the stories of the search relevance section. */
import { CALIBRATION_OUTCOME, FLOOR_SOURCE } from '../model/codes'
import type { FloorClient, FloorState } from '../model/types'

export const STATE: FloorState = {
  floor: 0.41,
  source: FLOOR_SOURCE.CALIBRATED,
  model: 'garden-embed-small',
  automaticFloor: 0.41,
  isManual: false,
  manualFloor: 0,
  calibration: {
    median: 0.27,
    spread: 0.07,
    histogram: [0, 2, 6, 11, 7, 3, 1, 0, 0, 0],
    queryCount: 200,
    chunkCount: 500,
    calibratedAt: 1_776_000_000,
  },
}

export const createClient = (state: FloorState): FloorClient => ({
  getFloor: async () => state,
  calibrateFloor: async () => ({ outcome: CALIBRATION_OUTCOME.DONE, state }),
  setFloor: async (request) => ({
    state: {
      ...state,
      isManual: request.isManual,
      manualFloor: request.floor,
      floor: request.isManual ? request.floor : state.automaticFloor,
    },
  }),
  probeFloor: async () => ({ bestSimilarity: 0.46, floor: state.floor, doesPass: true }),
})
