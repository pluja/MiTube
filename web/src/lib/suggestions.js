// The Inbox's review of the AI's suggestions, from what
// GET /api/admin/inbox/suggestions answers.
import { plural } from './format.js';

/** "Its title changed since the AI suggested this.", by someone or an AI run that applied its text; '' if nothing did. */
export function changedText(changed) {
  return changed.length ? `Its ${changed.join(' and ')} changed since the AI suggested this.` : '';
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
