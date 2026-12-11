import { after, before, describe, it, mock } from 'node:test';
import assert from 'node:assert/strict';
import {
  ago, bytes, chapters, clock, datePattern, dateSpan, daysUntil, duration, foundAt, fullDate, hue, isoDate,
  languageName, likedBy, people, plural, relTime, roughly, timeParts, untilDay, views,
} from '../src/lib/format.js';

// Today is Thursday 10 December 2026, 9:00 in the viewer's timezone.
const now = new Date(2026, 11, 10, 9, 0);
before(() => mock.timers.enable({ apis: ['Date'], now }));
after(() => mock.timers.reset());

// Dates are written in the viewer's language, so the expected text comes
// from Intl too, whatever the machine's locale.
const relative = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
const formatted = (options, ...dateParts) => new Intl.DateTimeFormat(undefined, options).format(new Date(...dateParts));

describe('clock', () => {
  it('shows minutes and seconds, and hours when there are some', () => {
    assert.equal(clock(0), '0:00');
    assert.equal(clock(5), '0:05');
    assert.equal(clock(62), '1:02');
    assert.equal(clock(3723), '1:02:03');
    assert.equal(clock(36000), '10:00:00');
  });

  it('rounds to the nearest second', () => {
    assert.equal(clock(59.6), '1:00');
    assert.equal(clock(0.4), '0:00');
  });
});

describe('duration', () => {
  it('is empty for an unknown length', () => {
    assert.equal(duration(0), '');
    assert.equal(duration(undefined), '');
    assert.equal(duration(65), '1:05');
  });
});

describe('roughly', () => {
  it('rounds to minutes, then to half hours', () => {
    assert.equal(roughly(30), 'a minute');
    assert.equal(roughly(75), 'a minute');
    assert.equal(roughly(90), '2 minutes');
    assert.equal(roughly(25 * 60), '25 minutes');
    assert.equal(roughly(3600), 'an hour');
    assert.equal(roughly(5400), '1.5 hours');
    assert.equal(roughly(2 * 3600 + 100), '2 hours');
  });
});

describe('datePattern', () => {
  // As the details form checks a date: the whole value, with the v flag.
  const wholeDate = new RegExp(`^(?:${datePattern})$`, 'v');

  it('accepts a day, a month, a year, a decade and a span', () => {
    for (const date of ['2009-08-02', '1997-12', '1990', '1990s', "1990's", '1985/1992', '1985-1992', '1985 – 1992', '1997-12/1998-03']) {
      assert.ok(wholeDate.test(date), date);
    }
  });

  it('rejects anything else', () => {
    for (const text of ['yesterday', '90s', '2009-8-2', '2009-08-02-01', '']) {
      assert.ok(!wholeDate.test(text), text);
    }
  });
});

describe('dateSpan', () => {
  it('gives the first and last day a date can mean', () => {
    assert.deepEqual(dateSpan('2009-08-02'), ['2009-08-02', '2009-08-02']);
    assert.deepEqual(dateSpan('1997-12'), ['1997-12-01', '1997-12-31']);
    assert.deepEqual(dateSpan('1997-04'), ['1997-04-01', '1997-04-30']);
    assert.deepEqual(dateSpan('1990'), ['1990-01-01', '1990-12-31']);
    assert.deepEqual(dateSpan('1985/1992'), ['1985-01-01', '1992-12-31']);
    assert.deepEqual(dateSpan('1997-12/1998-03'), ['1997-12-01', '1998-03-31']);
  });

  it('knows leap years', () => {
    assert.deepEqual(dateSpan('2024-02'), ['2024-02-01', '2024-02-29']);
    assert.deepEqual(dateSpan('2023-02'), ['2023-02-01', '2023-02-28']);
  });
});

describe('ago', () => {
  it('counts calendar days', () => {
    assert.equal(ago('2026-12-10'), relative.format(0, 'day'));
    assert.equal(ago('2026-12-09'), relative.format(-1, 'day'));
    assert.equal(ago('2026-12-11'), relative.format(1, 'day'));
  });

  it('uses weeks, months and years for longer ago', () => {
    assert.equal(ago('2026-11-19'), relative.format(-3, 'week'));
    assert.equal(ago('2026-10-10'), relative.format(-2, 'month'));
    assert.equal(ago('2016-12-10'), relative.format(-10, 'year'));
  });

  it('dates a month or a year from its middle', () => {
    assert.equal(ago('1997-12'), relative.format(-29, 'year'));
    assert.equal(ago('1990'), relative.format(-36, 'year'));
  });

  it('gives a span of years as a range', () => {
    assert.equal(ago('1985/1992'), '34–41 years ago');
  });
});

describe('fullDate', () => {
  it('says as much as the date knows', () => {
    assert.equal(fullDate('2009-07-14'), formatted({ day: 'numeric', month: 'short', year: 'numeric' }, 2009, 6, 14));
    assert.equal(fullDate('1997-12'), formatted({ month: 'short', year: 'numeric' }, 1997, 11));
    assert.equal(fullDate('1990'), formatted({ year: 'numeric' }, 1990, 0));
  });

  it('writes a span as a range', () => {
    const years = new Intl.DateTimeFormat(undefined, { year: 'numeric' });
    assert.equal(fullDate('1985/1992'), years.formatRange(new Date(1985, 0), new Date(1992, 0)));
    assert.equal(fullDate('1997-12/1998'), `${fullDate('1997-12')} – ${fullDate('1998')}`);
  });
});

describe('bytes', () => {
  it('uses the largest unit below 1024', () => {
    assert.equal(bytes(0), '0 B');
    assert.equal(bytes(1023), '1023 B');
    assert.equal(bytes(1536), '1.5 KB');
    assert.equal(bytes(5 * 1024 ** 3), '5.0 GB');
  });
});

describe('people', () => {
  it('names up to three, then counts the rest', () => {
    assert.equal(people({}), 'Family');
    assert.equal(people({ people: [] }), 'Family');
    assert.equal(people({ people: ['Maya', 'Leo', 'Grandma'] }), 'Maya, Leo, Grandma');
    assert.equal(people({ people: ['Maya', 'Leo', 'Grandma', 'Dad'] }), 'Maya, Leo and 2 more');
  });
});

describe('hue', () => {
  it('gives the same text the same hue on the colour wheel', () => {
    for (const text of ['', 'Maya', '2026-08-02_crete-beach-day', 'Zoë 🎂']) {
      const angle = hue(text);
      assert.equal(hue(text), angle);
      assert.ok(Number.isInteger(angle) && angle >= 0 && angle < 360, `${text}: ${angle}`);
    }
  });
});

describe('relTime', () => {
  const fromNow = (ms) => new Date(now.getTime() + ms).toISOString();

  it('is "just now" within a minute', () => {
    assert.equal(relTime(fromNow(-30e3)), 'just now');
  });

  it('uses the largest whole unit', () => {
    assert.equal(relTime(fromNow(-5 * 60e3)), relative.format(-5, 'minute'));
    assert.equal(relTime(fromNow(3 * 3600e3)), relative.format(3, 'hour'));
    assert.equal(relTime(fromNow(-24 * 3600e3)), relative.format(-1, 'day'));
    assert.equal(relTime(fromNow(14 * 24 * 3600e3)), relative.format(2, 'week'));
  });
});

describe('plural and views', () => {
  it('pluralise the word unless there is exactly one', () => {
    assert.equal(plural(1, 'video'), '1 video');
    assert.equal(plural(0, 'video'), '0 videos');
    assert.equal(plural(2, 'person', 'people'), '2 people');
    assert.equal(plural(1, 'person', 'people'), '1 person');
  });

  it('views has a word for none', () => {
    assert.equal(views(0), 'No views yet');
    assert.equal(views(1), '1 view');
    assert.equal(views(12), '12 views');
  });
});

describe('isoDate', () => {
  it('is the day in the viewer\'s timezone, not in UTC', () => {
    assert.equal(isoDate(new Date(2026, 0, 5, 0, 30)), '2026-01-05');
    assert.equal(isoDate(new Date(2026, 0, 5, 23, 30)), '2026-01-05');
  });

  it('is today by default', () => {
    assert.equal(isoDate(), '2026-12-10');
  });
});

describe('daysUntil', () => {
  it('counts days from today', () => {
    assert.equal(daysUntil('2026-12-10'), 0);
    assert.equal(daysUntil('2026-12-11'), 1);
    assert.equal(daysUntil('2026-12-01'), -9);
    assert.equal(daysUntil('2027-01-01'), 22);
  });

  it('takes 29 February in a common year as 1 March', () => {
    assert.equal(daysUntil('2027-02-29'), 81);
    assert.equal(daysUntil('2027-03-01'), 81);
  });
});

describe('untilDay', () => {
  it('says today and tomorrow in words', () => {
    assert.equal(untilDay('2026-12-10'), 'today');
    assert.equal(untilDay('2026-12-11'), 'tomorrow');
  });

  it('names the weekday within a week, and the date after', () => {
    assert.equal(untilDay('2026-12-16'), 'on ' + formatted({ weekday: 'long' }, 2026, 11, 16));
    assert.equal(untilDay('2026-12-17'), 'on ' + formatted({ day: 'numeric', month: 'long' }, 2026, 11, 17));
  });
});

describe('timeParts', () => {
  it('splits out timestamps with their seconds', () => {
    assert.deepEqual(timeParts('Cake at 1:05, candles at 1:02:03.'), [
      { text: 'Cake at ' },
      { text: '1:05', t: 65 },
      { text: ', candles at ' },
      { text: '1:02:03', t: 3723 },
      { text: '.' },
    ]);
  });

  it('leaves text without timestamps whole', () => {
    assert.deepEqual(timeParts('Shot in 16:9, the score was 2:1'), [{ text: 'Shot in 16:9, the score was 2:1' }]);
  });
});

describe('chapters', () => {
  it('reads "0:00 Title" lines, skipping the rest', () => {
    const description = 'A day at the lake.\n0:00 Arrival\n1:30 – Lunch\nThen we swam.\n1:02:03 Home again';
    assert.deepEqual(chapters(description), [
      { t: 0, title: 'Arrival' },
      { t: 90, title: 'Lunch' },
      { t: 3723, title: 'Home again' },
    ]);
  });

  it('needs at least two, starting at 0:00, in order', () => {
    assert.deepEqual(chapters('0:00 Arrival'), []);
    assert.deepEqual(chapters('0:10 Arrival\n1:30 Lunch'), []);
    assert.deepEqual(chapters('0:00 Arrival\n2:00 Lunch\n1:00 Swim'), []);
    assert.deepEqual(chapters('0:00 Arrival\n0:00 Lunch'), []);
  });

  it('is empty without a description', () => {
    assert.deepEqual(chapters(), []);
    assert.deepEqual(chapters(''), []);
  });
});

describe('foundAt', () => {
  it('says when a search result shows or says what was searched for', () => {
    assert.deepEqual(foundAt({ seenAt: 83 }), { at: 83, text: 'Seen at 1:23' });
    assert.deepEqual(foundAt({ saidAt: 1390.5 }), { at: 1390.5, text: 'Said at 23:11' });
    assert.deepEqual(foundAt({ seenAt: 0 }), { at: 0, text: 'Seen at 0:00' });
    assert.equal(foundAt({}), null);
  });
});

describe('likedBy', () => {
  it('names up to three, then counts the rest', () => {
    assert.equal(likedBy([]), 'Be the first to like this');
    assert.equal(likedBy(['Maya']), 'Liked by Maya');
    assert.equal(likedBy(['Maya', 'Leo', 'Grandma']), 'Liked by Maya, Leo, Grandma');
    assert.equal(likedBy(['Maya', 'Leo', 'Grandma', 'Dad']), 'Liked by Maya, Leo and 2 others');
  });
});

describe('languageName', () => {
  it('names a language in English, or keeps a code it cannot read', () => {
    assert.equal(languageName('en'), 'English');
    assert.equal(languageName('es'), 'Spanish');
    assert.equal(languageName('not a language'), 'not a language');
  });
});
