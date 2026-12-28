// The time limits of the web tests, in one place for the test setup and the Vitest configuration.

/** The value of an environment variable as a whole number of milliseconds, or the default. */
function milliseconds(name: string, fallback: number): number {
  // Read through globalThis: the test setup is type-checked as browser code, which knows no process.
  const env = (globalThis as { process?: { env?: Record<string, string | undefined> } }).process?.env
  const n = Number(env?.[name])
  return Number.isFinite(n) && n > 0 ? Math.round(n) : fallback
}

/**
 * How long findBy… and waitFor wait for the page. The default of one second of the library is too short on a busy
 * machine, where a whole page with its requests takes longer to draw; a test that passes returns as soon as the
 * element is there, so the longer limit costs nothing. SPNG_TEST_WAIT_MS changes it.
 */
export const WAIT_FOR_PAGE_MS = milliseconds('SPNG_TEST_WAIT_MS', 5000)

/**
 * How long one test may take. It has to end after the waits inside it: a test with the same limit as its waits is
 * cut off before findBy… can name the element it was waiting for. Several waits in a row fit as well.
 * SPNG_TEST_TIMEOUT_MS changes it.
 */
export const TEST_TIMEOUT_MS = milliseconds('SPNG_TEST_TIMEOUT_MS', WAIT_FOR_PAGE_MS * 4)
