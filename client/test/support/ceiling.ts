/** CALL_CEILING is the most entries one recording double accepts in a test. */
export const CALL_CEILING = 10_000;

// KEEP THE CEILING. A loop under test that never ends and keeps calling a
// double must fail its test here. Without it the log grows until the machine
// has no memory left, and in a full mutation run a test in a runner beside it
// then runs out of time, which counts that runner's mutant as killed.
/** record appends entry to log, and throws once log holds CALL_CEILING. */
export function record<T>(log: T[], entry: T): void {
  if (log.length >= CALL_CEILING) {
    throw new Error(`a recording double took more than ${CALL_CEILING} entries in one test`);
  }
  log.push(entry);
}
