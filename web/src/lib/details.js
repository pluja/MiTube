// The edit form's details while the video changes on the server: an AI run
// or the Inbox writes its title, a face is named, someone else edits it.

const lists = ['tags', 'people', 'authors'];
const names = { title: 'title', description: 'description', date: 'date', downloadable: 'download setting' };
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);

/**
 * The form once the video went from before to after, all three as the form
 * holds them: what the person hasn't edited follows the video, what they
 * edited stays theirs, and lists take both. kept: the fields they edited
 * that changed on the server too, which saving would replace.
 */
export function mergeDetails(form, before, after) {
  const details = { ...form };
  const kept = [];
  for (const field of Object.keys(after)) {
    if (same(form[field], before[field])) details[field] = after[field];
    else if (lists.includes(field)) details[field] = mergeList(form[field], before[field], after[field]);
    else if (!same(before[field], after[field]) && !same(form[field], after[field])) kept.push(field);
  }
  return { details, kept };
}

/** The person's list, with what the server added and without what it took off. */
function mergeList(mine, before, after) {
  return [
    ...mine.filter((x) => after.includes(x) || !before.includes(x)),
    ...after.filter((x) => !before.includes(x) && !mine.includes(x)),
  ];
}

/** "The title changed while you were editing. Saving keeps yours.", or '' when nothing was kept. */
export function keptText(kept) {
  if (!kept.length) return '';
  return `The ${kept.map((field) => names[field] ?? field).join(' and ')} changed while you were editing. Saving keeps yours.`;
}
