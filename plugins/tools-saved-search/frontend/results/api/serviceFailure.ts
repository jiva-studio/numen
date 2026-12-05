import { ReportedError } from '@numen/plugin-sdk'

/** A call the backend answered with a failure, or that did not reach it; the message is the backend's and is shown as it is. */
export class ServiceFailure extends ReportedError {}
