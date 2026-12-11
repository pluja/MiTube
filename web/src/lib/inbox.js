import { plural } from './format.js';

const done = { published: 'Published', hidden: 'Hid', '': 'Put back' };

/** What deciding about source videos did: of one, { title }, or of many, { count }. */
export function decidedText(decision, { title, count }) {
  return `${done[decision]} ${title === undefined ? plural(count, 'video') : `"${title}"`}`;
}

// The server reads at most 64 KiB of a request; 200 ids stay well under it.
const idsPerRequest = 200;

/** send(ids) for a long list of ids, a part at a time, one after another. */
export async function inBatches(ids, send, size = idsPerRequest) {
  for (let start = 0; start < ids.length; start += size) await send(ids.slice(start, start + size));
}
