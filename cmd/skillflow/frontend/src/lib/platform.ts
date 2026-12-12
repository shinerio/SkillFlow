/**
 * Runtime mode detection. Kept in its own module so backendClient and shell
 * can both use it without a circular import. The same built frontend serves
 * the Wails desktop apps and the headless server build.
 */
export const isWeb = typeof window === 'undefined' || !(window as any).go?.main?.App
