// The planning screens' names for the level and the audience choice.

import type { ShowLevelKind } from './plan-publishing';
import type { AudienceSize } from './planning-api';

/** Sheet 1c P1: "Text · free / Video · paid". */
export const LEVEL_TEXT: Record<ShowLevelKind, string> = {
  text: 'Text · free',
  video: 'Video · paid',
};

/** Sheet 1c P3 and its "what the page shows" (revision 14, Sheet A). */
export const AUDIENCE_TEXT: Record<
  AudienceSize,
  { readonly label: string; readonly hint: string }
> = {
  small: {
    label: 'Small',
    hint: 'A newly approved question appears for viewers in about 2 seconds.',
  },
  large: {
    label: 'Large',
    hint: 'For very large audiences: a newly approved question appears in about 15–20 seconds.',
  },
};
