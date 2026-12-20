/**
 * What the connection store reports when the core refuses a change or a read fails.
 */
// Stryker disable StringLiteral: interface copy that code never compares

const toUpperFirst = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)

export const CONNECTION_WORDS = {
  loadFailed: 'The connections could not be read.',
  describeFailure: (failure: { readonly error: string; readonly message: string }): string => {
    switch (failure.error) {
      case 'nameTaken':
        return 'Another connection has this name.'
      case 'invalidField':
        return failure.message === ''
          ? 'A value is not accepted.'
          : `${toUpperFirst(failure.message)}.`
      case 'typeUnavailable':
        return 'No installed plugin provides this type of connection.'
      case 'keyStoreFailed':
        return 'The key could not be stored or removed. Check the system keychain.'
      case 'staleRevision':
        return 'Another window changed this connection. Save again to replace its changes.'
      case 'notFound':
        return 'This connection no longer exists.'
      default:
        return failure.message
    }
  },
}
