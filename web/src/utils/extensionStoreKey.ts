// Same rule as the server's storeKeyPattern (internal/domain/extension_store.go).
// Checked in the browser too, so a key from an extension iframe never reaches a
// URL the browser, or a proxy in front of the server, could normalise into another path.
const STORE_KEY = /^[a-z][a-z0-9:_-]{0,63}$/

export function isValidExtensionStoreKey(key: string): boolean {
  return STORE_KEY.test(key) && !key.includes('..')
}
