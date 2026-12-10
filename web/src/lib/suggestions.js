// The Inbox's review of the AI's suggestions, from what
// GET /api/admin/inbox/suggestions answers.
import { plural } from './format.js';

/** "Someone changed its title since the AI suggested this.", or '' if nobody did. */
export function changedText(changed) {
  return changed.length ? `Someone changed its ${changed.join(' and ')} since the AI suggested this.` : '';
}

/** The body that accepts a suggestion as the reviewer edited it: only what the AI may change. */
export function editsFor(suggestion, form) {
  const edits = { tags: form.tags };
  if (suggestion.title) edits.title = form.title;
  if (suggestion.description) edits.description = form.description;
  return edits;
}

/** "Accepted 8 suggestions. 2 are left for you to check." */
export function acceptedText({ accepted, skipped }) {
  const done = `Accepted ${plural(accepted, 'suggestion')}.`;
  if (!skipped.length) return done;
  return `${done} ${skipped.length === 1 ? '1 is' : `${skipped.length} are`} left for you to check.`;
}
