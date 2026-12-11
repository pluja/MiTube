import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { changedLines, lineAt, searchLines } from '../src/lib/transcript.js';

const lines = [
  { start: 1, end: 3, text: 'Who brought the basket?' },
  { start: 4.5, end: 6, text: 'Pass the strawberries, Maya' },
  { start: 9, end: 10, text: 'Más fresas, por favor' },
];

describe('lineAt', () => {
  it('is the last line started by then, also in a pause between lines', () => {
    assert.equal(lineAt(lines, 0.5), -1);
    assert.equal(lineAt(lines, 1), 0);
    assert.equal(lineAt(lines, 4), 0);
    assert.equal(lineAt(lines, 5), 1);
    assert.equal(lineAt(lines, 60), 2);
    assert.equal(lineAt([], 5), -1);
  });
});

describe('searchLines', () => {
  it('lists every line when nothing is searched for', () => {
    assert.deepEqual(searchLines(lines, ' ').map((l) => [l.index, l.range]), [[0, null], [1, null], [2, null]]);
  });

  it('keeps the lines that say it, forgiving case and accents, with where', () => {
    assert.deepEqual(searchLines(lines, 'THE').map((l) => [l.index, l.range]), [[0, [12, 15]], [1, [5, 8]]]);
    assert.deepEqual(searchLines(lines, 'mas fresas').map((l) => [l.index, l.line.text.slice(...l.range)]), [[2, 'Más fresas']]);
    assert.deepEqual(searchLines(lines, 'kiwi'), []);
  });
});

describe('changedLines', () => {
  it('lists the lines whose words changed, tidied, by their place', () => {
    const texts = ['Who brought the basket?', '  Pass the  strawberries,\nMaya ', '  Más fresas, por favor!'];
    assert.deepEqual(changedLines(lines, texts), [{ line: 2, text: 'Más fresas, por favor!' }]);
  });

  it('takes out a line left empty', () => {
    assert.deepEqual(changedLines(lines, [' ', lines[1].text, lines[2].text]), [{ line: 0, text: '' }]);
  });

  it('is empty while nothing changed', () => {
    assert.deepEqual(changedLines(lines, lines.map((l) => l.text)), []);
  });
});
