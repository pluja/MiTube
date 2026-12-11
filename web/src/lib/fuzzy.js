// Ranks a list of options against what someone types, forgiving case, accents and typos.

const MARKS = /\p{M}/gu;
const WORDS = /[\p{L}\p{N}]+/gu;
const NUMBERS = /\d+/g;
// Letters that don't decompose into a base letter and an accent.
const LETTERS = { ø: 'o', ł: 'l', đ: 'd', ħ: 'h', ı: 'i', ß: 'ss', æ: 'ae', œ: 'oe' };

// Best first. A typo match is worth less the more edits it took.
const EXACT = 0, PREFIX = 1, WORD_START = 2, SUBSTRING = 3, TYPO = 4, IN_ORDER = 6;
const TIERS = 7;
const IN_ORDER_FROM = 4; // query length from which in-order letters count as a match

const isAscii = (text) => /^[\x00-\x7f]*$/.test(text);

// The text in lower case without accents, and where each of its characters
// came from in the original (one more entry for the end), or null when that's
// the same place.
function folded(text) {
  if (isAscii(text)) return { text: text.toLowerCase(), from: null };
  let out = '';
  const from = [];
  let at = 0;
  for (const char of text) {
    const lower = char.toLowerCase();
    const base = LETTERS[lower] ?? lower.normalize('NFD').replace(MARKS, '');
    for (let i = 0; i < base.length; i++) from.push(at);
    out += base;
    at += char.length;
  }
  from.push(at);
  return { text: out, from };
}

export const fold = (text) => folded(text).text;
const normalized = (text) => fold(text).trim().replace(/\s+/g, ' ');

/** Where query first is in text, forgiving case and accents: [start, end) of text, or null. */
export function findIn(text, query) {
  const wanted = normalized(query);
  const folding = folded(text);
  const start = wanted ? folding.text.indexOf(wanted) : -1;
  if (start < 0) return null;
  const end = start + wanted.length;
  return folding.from ? [folding.from[start], folding.from[end]] : [start, end];
}

// More letters typed allow more typos; digits allow none, so 2024 isn't a typo of 2023.
function allowedEdits(query) {
  const letters = query.match(/\p{L}/gu)?.length ?? 0;
  return letters < 3 ? 0 : letters < 7 ? 1 : 2;
}

// Rows of the edit-distance table, kept between calls.
let rows = [[], [], []];

// The fewest edits (insert, delete, change, or swap two neighbours) that turn
// the query into a prefix of text[start…], and that prefix's length; null when
// it takes more than max.
function prefixEdits(query, text, start, max) {
  const width = Math.min(text.length - start, query.length + max);
  if (rows[0].length <= width) rows = rows.map(() => new Array(width + 1));
  let [before, previous, current] = rows;
  for (let j = 0; j <= width; j++) previous[j] = j;
  for (let i = 1; i <= query.length; i++) {
    current[0] = i;
    let rowBest = i;
    for (let j = 1; j <= width; j++) {
      const q = query[i - 1], t = text[start + j - 1];
      let cost = Math.min(previous[j] + 1, current[j - 1] + 1, previous[j - 1] + (q === t ? 0 : 1));
      if (i > 1 && j > 1 && q === text[start + j - 2] && query[i - 2] === t) cost = Math.min(cost, before[j - 2] + 1);
      current[j] = cost;
      if (cost < rowBest) rowBest = cost;
    }
    if (rowBest > max) return null;
    [before, previous, current] = [previous, current, before];
  }
  // Of the prefixes that take fewest edits, the one closest to the query's length.
  let best = null;
  for (let j = 0; j <= width; j++) {
    const better = !best || previous[j] < best.edits
      || (previous[j] === best.edits && Math.abs(j - query.length) < Math.abs(best.length - query.length));
    if (better) best = { edits: previous[j], length: j };
  }
  return best.edits <= max ? best : null;
}

function inOrder(query, text) {
  let at = 0;
  for (const char of query) {
    at = text.indexOf(char, at) + 1;
    if (!at) return false;
  }
  return true;
}

const wordStarts = (text) => Array.from(text.matchAll(WORDS), (m) => m.index);

// [tier, start, end] in the folded text, or null when it doesn't match.
function match(query, text) {
  if (text === query) return [EXACT, 0, text.length];
  if (text.startsWith(query)) return [PREFIX, 0, query.length];
  const starts = wordStarts(text);
  const at = text.indexOf(query);
  if (at >= 0) {
    const word = starts.find((s) => text.startsWith(query, s));
    return word === undefined ? [SUBSTRING, at, at + query.length] : [WORD_START, word, word + query.length];
  }
  // Past here a match is fuzzy, and fuzzy only in words: the numbers typed must be there as typed.
  const numbers = query.match(NUMBERS) ?? [];
  if (!numbers.every((n) => text.includes(n))) return null;
  const max = allowedEdits(query);
  if (max) {
    let best = null;
    for (const start of starts[0] === 0 ? starts : [0, ...starts]) {
      const found = prefixEdits(query, text, start, best ? best.edits - 1 : max);
      if (found) best = { ...found, start };
      if (best?.edits === 1) break;
    }
    if (best) return [TYPO + best.edits - 1, best.start, best.start + best.length];
  }
  if (query.length >= IN_ORDER_FROM && inOrder(query, text)) return [IN_ORDER, -1, -1];
  return null;
}

/*
  The options that match the query, best first: the whole text, its start, the
  start of any word in it, anywhere in it, within a typo or two (of the whole
  text or the start of a word), then its letters in order. Typos are only
  forgiven in words: numbers have to be there as typed. Options that match
  equally keep their order. Each comes as { option, text, range }, range being
  [start, end) of the matched part of text, or null.
*/
export function rank(query, options, toText = String) {
  const wanted = normalized(query);
  if (!wanted) return options.map((option) => ({ option, text: toText(option), range: null }));
  const tiers = Array.from({ length: TIERS }, () => []);
  for (const option of options) {
    const text = toText(option);
    const folding = folded(text);
    const found = match(wanted, folding.text);
    if (!found) continue;
    const [tier, start, end] = found;
    const range = start < 0 ? null : folding.from ? [folding.from[start], folding.from[end]] : [start, end];
    tiers[tier].push({ option, text, range });
  }
  return tiers.flat();
}

/*
  What a name or tag picker offers for what's typed, given its options as
  strings: the best `limit` matches, then what was typed as a new value,
  unless it's one of them already (whatever its case or accents). Nothing
  when nothing matches: what was typed stands. Each is { value, range }, the
  new one with isNew: true.
*/
export function suggest(query, options, limit) {
  const typed = query.trim();
  const found = rank(typed, options).slice(0, limit).map(({ option, range }) => ({ value: option, range }));
  const known = found.some((f) => normalized(f.value) === normalized(typed));
  return !typed || !found.length || known ? found : [...found, { value: typed, range: null, isNew: true }];
}
