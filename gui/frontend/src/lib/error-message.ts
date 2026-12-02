/** The text of a thrown value: an Error's message, or the value's string form. */
export function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
