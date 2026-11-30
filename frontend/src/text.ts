// Small text helpers shared by the components.

import type { Problem } from "./types";

/** One problem of a deck file in a sentence, with its line and field when it has them.
 * The Go side never puts a value of the file into a problem, so this shows no secret. */
export function describeProblem(problem: Problem): string {
  const where = [problem.line > 0 ? `Line ${problem.line}` : "", problem.field]
    .filter(Boolean)
    .join(", ");
  const text = problem.text.charAt(0).toUpperCase() + problem.text.slice(1);
  return where ? `${where}: ${problem.text}` : text;
}

/** The message of a failed call, whatever was thrown, as a sentence: Go writes its
 * errors in lower case. */
export function messageOf(reason: unknown): string {
  const text = reason instanceof Error ? reason.message : String(reason);
  return text.charAt(0).toUpperCase() + text.slice(1);
}

/** An AWS account ID with all but its last four digits hidden, for screens that may be
 * shared or recorded. */
export function maskAccount(account: string): string {
  if (account.length <= 4) {
    return account;
  }
  return "*".repeat(account.length - 4) + account.slice(-4);
}

/** The text with every occurrence of the account ID masked, such as in an ARN. */
export function maskIn(text: string, account: string): string {
  return account ? text.split(account).join(maskAccount(account)) : text;
}
