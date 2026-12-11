import { fullDate, plural } from './format.js';

const labels = {
  title: 'Title', description: 'Description', date: 'Filmed on', tags: 'Tags',
  people: 'People', authors: 'Filmed by', downloadable: 'Family can download',
};

/** A person's name, "AI · model" (with who accepted it, on review) or "MiTube". */
export function changedBy(by) {
  if (by.kind === 'person') return by.name;
  if (by.kind === 'ai') return `AI · ${by.model}${by.name ? `, accepted by ${by.name}` : ''}`;
  return 'MiTube';
}

const shorten = (text, most = 80) => (text.length > most ? `${text.slice(0, most - 1).trimEnd()}…` : text);

/** One side of a change: the field as meta.json had it, with the keys that go with it. */
function shown(field, value) {
  const v = value[field];
  if (Array.isArray(v)) return v.length ? v.join(', ') : 'none';
  if (field === 'downloadable') return v ? 'yes' : 'no';
  if (field === 'date') return fullDate(v) + (value.dateGuessed ? " (only the file's date)" : '');
  return v ? `“${shorten(v.replace(/\s+/g, ' '))}”` : 'empty';
}

/** A list's names added and taken off, or '' when only their order changed. */
function listChange(before, after) {
  const added = after.filter((x) => !before.includes(x)), removed = before.filter((x) => !after.includes(x));
  return [added.length && `added ${added.join(', ')}`, removed.length && `removed ${removed.join(', ')}`].filter(Boolean).join('; ');
}

/** What a change did, in a line: "Title: “Snow” → “Snow day”", "People: added Maya". */
export function changeText(change) {
  const { field, old, new: now } = change;
  if (field === 'subtitles') return `Subtitles: ${plural(change.lines, 'line')} fixed by hand`;
  const label = labels[field] ?? field;
  if (!old) return `${label}: ${shown(field, now)} (when added)`;
  const listed = Array.isArray(now[field]) && listChange(old[field] ?? [], now[field]);
  return `${label}: ${listed || `${shown(field, old)} → ${shown(field, now)}`}`;
}
