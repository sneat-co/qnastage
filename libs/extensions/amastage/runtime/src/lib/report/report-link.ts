// D22 (approved, backstage docs/amastage EXECUTION_REPORT.md): every question
// and the show page carry a report link to the support inbox; the operator
// looks within one working day. A report is an e-mail: nothing is stored and
// no backend route is involved (STORAGE_SHEETS.md, "Reports (D22)").
//
// The inbox address is the operator's (G8) and is not in the code. Until the
// app provides it the link is off, so no page shows a link that goes nowhere.

import { InjectionToken } from '@angular/core';

/** The support inbox address; empty (the default) turns the report links off. */
export const AMASTAGE_SUPPORT_EMAIL = new InjectionToken<string>(
  'AMASTAGE_SUPPORT_EMAIL',
  { providedIn: 'root', factory: () => '' },
);

/**
 * The mailto link for a report. The subject names the show code and, for a
 * question, its ID, so the operator can find it. Undefined when no address is
 * configured.
 */
export function reportHref(
  email: string,
  code: string,
  questionID?: string,
): string | undefined {
  const to = email.trim();
  if (!to) return undefined;
  const what = questionID
    ? `question ${questionID} on show ${code}`
    : `show ${code}`;
  return `mailto:${to}?subject=${encodeURIComponent(`Report: ${what}`)}`;
}
