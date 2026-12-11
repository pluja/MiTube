import { beforeEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { registerHooks } from 'node:module';

// people.js reads the app's store, a Svelte module plain Node can't run, so
// it gets a plain stand-in.
const storeStandIn = 'data:text/javascript,export const store = { people: [] };';
registerHooks({
  resolve: (specifier, context, nextResolve) =>
    specifier.endsWith('/store.svelte.js') ? { url: storeStandIn, shortCircuit: true } : nextResolve(specifier, context),
});
const { store } = await import(storeStandIn);
const { ageAt, byScreenTime, credits, mergeTargets, nextBirthday, personOf, photoOf } = await import('../src/lib/people.js');

describe('personOf', () => {
  const ana = { name: 'Ana', accountId: 'u1', photo: '/media/people/ana.jpg' };
  const leo = { name: 'Leo' };
  beforeEach(() => { store.people = [ana, leo]; });

  it('finds someone by name, whatever its case', () => {
    assert.equal(personOf('leo'), leo);
    assert.equal(personOf('ANA'), ana);
  });

  it('finds the person linked to an account before going by name', () => {
    assert.equal(personOf('Mum', 'u1'), ana);
    assert.equal(personOf('Leo', 'u1'), ana);
  });

  it('goes by name when no one is linked to the account', () => {
    assert.equal(personOf('Leo', 'u2'), leo);
  });

  it('finds no one for an unknown name', () => {
    assert.equal(personOf('Grandma'), undefined);
    assert.equal(personOf(undefined), undefined);
  });

  it('photoOf gives their photo', () => {
    assert.equal(photoOf('Mum', 'u1'), ana.photo);
    assert.equal(photoOf('Leo'), undefined);
    assert.equal(photoOf('Grandma'), undefined);
  });
});

describe('ageAt', () => {
  it('counts a birthday only once it has come', () => {
    assert.equal(ageAt('2019-05-05', '2024-05-04'), 4);
    assert.equal(ageAt('2019-05-05', '2024-05-05'), 5);
  });

  it('gives a range when a vague date spans a birthday', () => {
    assert.equal(ageAt('2019-05-05', '2024'), '4–5');
    assert.equal(ageAt('2019-05-05', '2024-05'), '4–5');
    assert.equal(ageAt('2019-05-05', '2024-08'), 5);
    assert.equal(ageAt('2019-05-05', '2021/2022'), '1–3');
  });

  it('has no age before someone was born', () => {
    assert.equal(ageAt('2019-05-05', '2019-05-04'), null);
    assert.equal(ageAt('2019-05-05', '2018'), null);
  });

  it('starts from 0 when a vague date may be before the birth', () => {
    assert.equal(ageAt('2019-05-05', '2019'), 0);
    assert.equal(ageAt('2019-05-05', '2015/2020'), '0–1');
  });

  it('needs both dates', () => {
    assert.equal(ageAt(undefined, '2024'), null);
    assert.equal(ageAt('2019-05-05', ''), null);
  });

  it('has someone born on 29 February turn a year older on 1 March in other years', () => {
    assert.equal(ageAt('2016-02-29', '2017-02-28'), 0);
    assert.equal(ageAt('2016-02-29', '2017-03-01'), 1);
    assert.equal(ageAt('2016-02-29', '2020-02-29'), 4);
  });
});

describe('nextBirthday', () => {
  it('is today, later this year, or next year', () => {
    assert.deepEqual(nextBirthday('2019-12-10', '2026-12-10'), { on: '2026-12-10', turns: 7 });
    assert.deepEqual(nextBirthday('2019-12-25', '2026-12-10'), { on: '2026-12-25', turns: 7 });
    assert.deepEqual(nextBirthday('2019-05-05', '2026-12-10'), { on: '2027-05-05', turns: 8 });
  });

  it('is on 1 March for someone born on 29 February, unless it is a leap year', () => {
    assert.deepEqual(nextBirthday('2016-02-29', '2026-12-10'), { on: '2027-03-01', turns: 11 });
    assert.deepEqual(nextBirthday('2016-02-29', '2027-03-01'), { on: '2027-03-01', turns: 11 });
    assert.deepEqual(nextBirthday('2016-02-29', '2027-12-10'), { on: '2028-02-29', turns: 12 });
  });

  it('is null without a birthday, or for one still to come', () => {
    assert.equal(nextBirthday(undefined, '2026-12-10'), null);
    assert.equal(nextBirthday('2027-01-01', '2026-12-10'), null);
  });
});

describe('byScreenTime', () => {
  it('puts the most seen first, then those tagged but never seen, as tagged', () => {
    const cast = [
      { name: 'Leo', spans: [{ from: 0, to: 5 }] },
      { name: 'Maya', spans: [{ from: 0, to: 10 }, { from: 20, to: 25 }] },
    ];
    const video = { people: ['maya', 'Grandma', 'Dad'] };
    assert.deepEqual(byScreenTime(video, cast), [
      { name: 'Maya', spans: cast[1].spans, seconds: 15 },
      { name: 'Leo', spans: cast[0].spans, seconds: 5 },
      { name: 'Grandma', spans: [], seconds: 0 },
      { name: 'Dad', spans: [], seconds: 0 },
    ]);
  });

  it('lists the tagged people when no faces were found', () => {
    assert.deepEqual(byScreenTime({ people: ['Maya'] }).map((p) => p.name), ['Maya']);
    assert.deepEqual(byScreenTime({}), []);
  });
});

describe('credits', () => {
  it('says where someone appears and what they filmed', () => {
    assert.equal(credits({ videos: 5, filmed: 3 }), '5 videos · 3 filmed');
    assert.equal(credits({ videos: 1 }), '1 video');
    assert.equal(credits({ filmed: 2 }), '2 filmed');
    assert.equal(credits({}), '0 videos');
  });
});

describe('mergeTargets', () => {
  it('offers everyone else, with all their videos', () => {
    const people = [
      { name: 'Grandma Rose', videos: 12, filmed: 3 },
      { name: 'grandama', videos: 2, filmed: 0 },
      { name: 'Uncle Tom', videos: 0, filmed: 4 },
    ];
    assert.deepEqual(mergeTargets(people, 'Grandama'), [
      { value: 'Grandma Rose', label: 'Grandma Rose', count: 15 },
      { value: 'Uncle Tom', label: 'Uncle Tom', count: 4 },
    ]);
    assert.deepEqual(mergeTargets([], 'Grandama'), []);
  });
});
