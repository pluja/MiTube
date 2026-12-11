// A video's subtitles as its transcript: lines of { start, end, text }, times in seconds.
import { findIn } from './fuzzy.js';

/** The line being said at a time: the last one started by then, or -1 before the first. */
export const lineAt = (lines, time) => lines.findLastIndex((line) => line.start <= time);

/**
 * The lines that say what's searched for, forgiving case and accents, each as
 * { line, index, range }: range is [start, end) of the words found in its text.
 * With nothing searched for, every line, with no range.
 */
export function searchLines(lines, query) {
  const all = lines.map((line, index) => ({ line, index, range: null }));
  if (!query.trim()) return all;
  return all.map((item) => ({ ...item, range: findIn(item.line.text, query) })).filter((item) => item.range);
}

/** The longest line someone may write, in letters, as the server takes it. */
export const MAX_LINE = 500;

const tidy = (text) => text.trim().replace(/\s+/g, ' ');

/**
 * The lines whose words someone changed, as fixes for the server: [{ line, text }],
 * line being its place in lines and text its new words, '' to take it out.
 * texts: the words of each line, as they're being fixed.
 */
export function changedLines(lines, texts) {
  return lines.flatMap((line, index) => (tidy(texts[index]) === tidy(line.text) ? [] : [{ line: index, text: tidy(texts[index]) }]));
}
