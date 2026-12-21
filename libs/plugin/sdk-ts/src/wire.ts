/**
 * The entry of the window that hosts plugins: where the clients of the SDK send their requests. A
 * plugin never names the wire; the window does, before it starts the plugins.
 */
export { setWire, type Wire } from './transport'
