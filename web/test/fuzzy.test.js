import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { findIn, fold, rank, suggest } from '../src/lib/fuzzy.js';

const found = (query, options, toText) => rank(query, options, toText).map((r) => r.option);
const rangeOf = (query, text) => rank(query, [text])[0]?.range;

describe('fold', () => {
  it('drops case and accents', () => {
    assert.equal(fold('María José'), 'maria jose');
    assert.equal(fold('ÑANDÚ'), 'nandu');
    assert.equal(fold('François Çelik'), 'francois celik');
  });

  it('folds letters that have no separate accent', () => {
    assert.equal(fold('Søren Łukasz'), 'soren lukasz');
    assert.equal(fold('Straße'), 'strasse');
  });

  it('folds accents typed as separate marks', () => {
    assert.equal(fold('José'), 'jose');
  });
});

describe('findIn', () => {
  it('finds words anywhere, forgiving case and accents', () => {
    assert.deepEqual(findIn('Feliz cumpleaños, Maya', 'CUMPLEANOS'), [6, 16]);
    assert.deepEqual(findIn('Feliz cumpleaños', 'años'), [12, 16]);
    assert.deepEqual(findIn('Off we go', 'we  go '), [4, 9]);
  });

  it('gives the range in the text as written, when folding changes its length', () => {
    const text = 'Die Straße entlang';
    const [start, end] = findIn(text, 'strasse entlang');
    assert.equal(text.slice(start, end), 'Straße entlang');
  });

  it('finds nothing for nothing, or what isn’t there', () => {
    assert.equal(findIn('Hello', ''), null);
    assert.equal(findIn('Hello', '  '), null);
    assert.equal(findIn('Hello', 'bye'), null);
  });
});

describe('rank', () => {
  it('finds a name typed with two letters swapped', () => {
    assert.deepEqual(found('jonh', ['Anna', 'John', 'Mary']), ['John']);
  });

  it('puts the whole text before its start, a word’s start, the middle, a typo and letters in order', () => {
    const options = ['Leonardo', 'Leon', 'Noel Leon', 'Napoleon', 'Lena', 'Lime Orange Nut', 'Leo'];
    assert.deepEqual(found('leon', options), ['Leon', 'Leonardo', 'Noel Leon', 'Napoleon', 'Lena', 'Leo', 'Lime Orange Nut']);
  });

  it('matches the start of any word', () => {
    assert.deepEqual(found('smith', ['Goldsmith', 'Anna Smith']), ['Anna Smith', 'Goldsmith']);
    assert.deepEqual(rangeOf('smith', 'Anna Smith'), [5, 10]);
  });

  it('matches whatever the case and accents on either side', () => {
    assert.deepEqual(found('jose', ['María José', 'Joseph']), ['Joseph', 'María José']);
    assert.deepEqual(found('MARÍA', ['Maria']), ['Maria']);
    assert.deepEqual(found('nandu', ['Ñandú']), ['Ñandú']);
  });

  it('gives the matched range in the original text, accents and all', () => {
    assert.deepEqual(rangeOf('jose', 'María José'), [6, 10]);
    assert.deepEqual(rangeOf('mar', 'María José'), [0, 3]);
    assert.deepEqual(rangeOf('se', 'José Luis'), [2, 5]);
    assert.deepEqual(rangeOf('strasse', 'Hauptstraße'), [5, 11]);
  });

  it('allows no typo in one or two letters', () => {
    assert.deepEqual(found('jo', ['Ja', 'Jonas']), ['Jonas']);
  });

  it('allows one typo from three letters', () => {
    assert.deepEqual(found('aan', ['Ana', 'Bob']), ['Ana']);
    assert.deepEqual(found('anna', ['Anja', 'Ines']), ['Anja']);
    assert.deepEqual(found('anna', ['Arno']), []);
  });

  it('allows two typos from seven letters', () => {
    assert.deepEqual(found('elisabteh', ['Elizabeth']), ['Elizabeth']);
    assert.deepEqual(found('elisabtey', ['Elizabeth']), []);
  });

  it('counts a typo against the start of the text or of any word', () => {
    assert.deepEqual(found('jonh', ['Johnny', 'Anna Johnson', 'Bob']), ['Johnny', 'Anna Johnson']);
    assert.deepEqual(found('smiht', ['Anna Smith']), ['Anna Smith']);
    assert.deepEqual(found('jonh smiht', ['John Smith', 'John Smythe']), ['John Smith']);
    assert.deepEqual(rangeOf('jonh', 'Anna Johnson'), [5, 9]);
  });

  it('ranks one typo before two', () => {
    assert.deepEqual(found('grnadmoter', ['Grandmother', 'Grandmoter']), ['Grandmoter', 'Grandmother']);
  });

  it('takes letters in order only from four letters, and without a range', () => {
    assert.deepEqual(found('jsmth', ['John Smith']), ['John Smith']);
    assert.equal(rangeOf('jsmth', 'John Smith'), null);
    assert.deepEqual(found('jnt', ['John Smith']), []);
  });

  it('keeps the given order among equal matches', () => {
    assert.deepEqual(found('an', ['Anna', 'Ana', 'Andrés', 'Bob']), ['Anna', 'Ana', 'Andrés']);
  });

  it('gives every option, in order, for an empty query', () => {
    const all = rank('  ', ['Bob', 'Anna']);
    assert.deepEqual(all, [{ option: 'Bob', text: 'Bob', range: null }, { option: 'Anna', text: 'Anna', range: null }]);
  });

  it('ignores spaces around and doubled inside the query', () => {
    assert.deepEqual(found('  anna   smith ', ['Anna Smith']), ['Anna Smith']);
  });

  it('ranks any kind of option by its text', () => {
    const people = [{ id: 1, name: 'Anna Smith' }, { id: 2, name: 'John' }];
    assert.deepEqual(found('jonh', people, (p) => p.name), [people[1]]);
  });

  it('allows no typo in a number', () => {
    assert.deepEqual(found('2024', ['2023', '2024', '2014']), ['2024']);
  });

  it('needs the numbers typed, as typed, before forgiving a typo in the words', () => {
    assert.deepEqual(found('2024 hol', ['2023 Holidays', '2024 Holidays']), ['2024 Holidays']);
    assert.deepEqual(found('holidyas 2024', ['Holidays 2023', 'Holidays 2024']), ['Holidays 2024']);
    assert.deepEqual(found('hlidays 2024', ['Holidays 2023', 'Holidays 2024']), ['Holidays 2024']);
  });

  it('matches punctuation and digits as typed', () => {
    assert.deepEqual(found('2024/hol', ['2024/Holidays', 'Exports']), ['2024/Holidays']);
    assert.deepEqual(found('(1', ['Camera (1)', 'Camera 1']), ['Camera (1)']);
  });

  it('ranks a few thousand options quickly', () => {
    const first = ['Anna', 'John', 'María', 'Leo', 'Sophie', 'Lucas', 'Emma', 'Noah'];
    const last = ['Smith', 'García', 'Müller', 'Rossi', 'Dubois', 'Novak'];
    const options = Array.from({ length: 5000 }, (_, i) => `${first[i % 8]} ${last[i % 6]} ${i}`);
    const started = performance.now();
    for (const query of ['j', 'jo', 'jonh', 'maria garcia', 'muler', 'xyzzy']) rank(query, options);
    assert.ok(performance.now() - started < 500, 'six queries over 5,000 options took over half a second');
  });
});

describe('suggest', () => {
  const names = ['John', 'Johnny', 'Anna Smith', 'María José'];
  const offered = (query, options = names, limit = 50) => suggest(query, options, limit).map((s) => (s.isNew ? `new ${s.value}` : s.value));

  it('offers the best matches first, then what was typed as a new value', () => {
    assert.deepEqual(offered('jonh'), ['John', 'Johnny', 'new jonh']);
  });

  it('offers nothing new when what was typed is an option, whatever its case or accents', () => {
    assert.deepEqual(offered('john'), ['John', 'Johnny']);
    assert.deepEqual(offered('JOHN'), ['John', 'Johnny']);
    assert.deepEqual(offered('maria  jose'), ['María José']);
  });

  it('offers nothing at all when nothing matches, so what was typed stands', () => {
    assert.deepEqual(offered('xyz'), []);
  });

  it('offers every option, and nothing new, for an empty query', () => {
    assert.deepEqual(offered('  '), names);
  });

  it('trims what was typed', () => {
    assert.deepEqual(offered('  jo '), ['John', 'Johnny', 'María José', 'new jo']);
  });

  it('keeps to the limit, with the new value after it', () => {
    const many = Array.from({ length: 80 }, (_, i) => `Anna ${i}`);
    const got = suggest('ann', many, 50);
    assert.equal(got.length, 51);
    assert.deepEqual(got.at(-1), { value: 'ann', range: null, isNew: true });
  });

  it('gives each match its range for highlighting', () => {
    assert.deepEqual(suggest('smith', names, 50)[0], { value: 'Anna Smith', range: [5, 10] });
  });
});
