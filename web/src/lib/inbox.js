import { plural } from './format.js';

const done = { published: 'Published', hidden: 'Hid', '': 'Put back' };

/** What deciding about source videos did: of one, { title }, or of many, { count }. */
export function decidedText(decision, { title, count }) {
  return `${done[decision]} ${title === undefined ? plural(count, 'video') : `"${title}"`}`;
}
