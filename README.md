<p align="center">
  <img src="docs/logo.svg" alt="MiTube" width="112" height="112">
</p>

<h1 align="center">MiTube</h1>

<p align="center">
  A small website for your family's videos.<br>
  It looks and works like YouTube, but it runs on your own server and only the people you invite can see anything.
</p>

<p align="center">
  <img src="docs/screenshot-home.png" alt="Home page with the family videos" width="880">
</p>

<p align="center">
  <img src="docs/screenshot-watch.png" alt="Watching a video, with who appears in it" width="880">
</p>

<p align="center">
  <img src="docs/screenshot-people.png" alt="The People page" width="880">
</p>

<p align="center"><sub>Screenshots use public-domain home movies from the <a href="https://archive.org/details/prelinger">Prelinger Archives</a>.</sub></p>

## What it does

MiTube is one small container. Your videos stay in normal folders on your disk, and there is no
database. If MiTube disappeared tomorrow, you would still have your videos, and plain JSON files
with the titles, dates and comments.

**Watching**
- A home page, search and a watch page like YouTube's, in a light or dark theme.
- Comments, replies, likes and playlists; the videos you liked are listed for you under *Liked
  videos*, and a video you leave picks up where you left off.
- A player with chapters, playback speed, quality, subtitles, picture in picture and keyboard
  shortcuts. On a phone you tap to show the controls and double tap to skip.
- Videos your browser can't play (iPhone HEVC, old camcorder files, AVI…) are converted in the
  background. Big videos also get a smaller 720p copy for slow connections. Your originals are
  never changed.
- Install it as an app on your phone, and save videos to watch with no connection.

**Finding things**
- Search that finds words, best matches first, and understands occasions and dates: "Christmas
  2002", "Semana Santa 2009", "summer 2015 beach". It works in English, Spanish, Catalan, Italian,
  French, German and Portuguese.
- Filters for year, people, who filmed it, place, camera, tag and source.
- The filming date, camera and town are read from the video itself (GPS places are looked up
  offline, nothing leaves your server).
- A home page for exploring: a random memory, "on this day", a birthday coming up, what nobody
  has watched yet. "Events" groups videos into birthdays, yearly occasions like Christmas, and
  trips.

**People**
- Every person gets a page with their videos, a photo, a bio and a birthday. The birthday shows
  their age in each video ("Maya (5)").
- You can also say who filmed a video.
- Optional face recognition finds the people in your videos and suggests who is who. It uses the
  machine-learning container from [Immich](https://immich.app). If you already run Immich, plug
  MiTube into that. If not, you only need that one container, not the rest of Immich.

**Adding videos**
- Upload from the browser (big files go in pieces, so a bad connection won't break them), or just
  copy files into the library folder.
- Read-only sources: point MiTube at a NAS share, a USB disk or a phone backup. It lists those
  videos without touching the files, and you choose what to publish.
- Videos with no title get one made from the folder name, or from when and where they were
  filmed, never from a camera name like `IMG_4821`.

**Looking after the archive**
- A Tasks page shows the work MiTube does in the background (copies, faces, subtitles…) and starts
  more of it for many videos at once, overnight if you like.
- Each video keeps a history of changes to its details: who changed what, and when. A change can be
  put back, and so can everything an AI run wrote.
- A fingerprint of each original tells you when a file is damaged on disk, and finds the same file
  kept twice.

**Family and sharing**
- Accounts by invite link. Admins manage things, family members watch and comment.
- Guest links share one video or one playlist with someone who has no account. They always
  expire, can have a PIN, and can be switched off at any time.
- Downloading is off unless an admin allows it for a video.

**Optional AI**
- Subtitles (which also make what people say searchable), suggested titles and descriptions that
  you review first, and search by what's in the picture (*a red bus*, *birthday cake*). These use a
  service you point MiTube to. Nothing is bundled and nothing is on by default.

## Run it

With Docker Compose (see [`docker-compose.yml`](docker-compose.yml): it keeps the container locked down,
and lists every setting):

```sh
mkdir -p library data && sudo chown -R 1000 library data   # MiTube runs as user 1000
docker compose up -d
docker compose logs mitube        # first run: shows the one-time setup link
```

Or with `docker run`:

```sh
sudo chown -R 1000 /path/to/library /path/to/mitube-data
docker run -d --name mitube -p 8080:8080 \
  -v /path/to/library:/library \
  -v /path/to/mitube-data:/data \
  ghcr.io/pluja/mitube:latest
docker logs mitube                # first run: shows the one-time setup link
```

Images are built for x86 and ARM (a Raspberry Pi or most NAS boxes). `latest` is the newest release;
pin a version such as `1.2.0` (or `1.2` for its fixes) to upgrade when you choose. `edge` follows
every change on `main`. To build it yourself: `docker build -t mitube .`

The image is about 45 MB. It has its own small ffmpeg, built to read any video and write only what
MiTube needs.

On first start the log prints a **setup link** (`/setup/…`). Open it to create the admin account.
Until then, nobody can sign in, so no one else on your network can claim the admin account first.

On a phone or tablet, use the browser's "Install app" / "Add to Home Screen" option to install it as
an app. Installing (and secure cookies) need HTTPS when you're not on `localhost`: put it behind Caddy,
Tailscale Serve, or your NAS's reverse proxy, and set `MITUBE_TRUST_PROXY=1` so MiTube sees the
real client address and protocol. Only set that behind a proxy. Open pages update themselves through
a long-lived request to `/api/live`; MiTube asks nginx not to buffer it, and other proxies may need
response buffering turned off for that path.

With Podman rootless, add `--userns=keep-id` so the container can write to the mounted folders.

## The library format

The **folder is the source of truth**. MiTube keeps no database. It rebuilds its index from disk at
startup (or when you start *Look for new files* on the Tasks page). The app is usable right away while it scans; a large
library on a slow disk just shows placeholders for a moment. While it runs, MiTube looks for new
files every 10 minutes (change it on the Tasks page, or turn it off). It compares folder dates, reads
only the folders that changed, and rescans when a video or folder was added, removed or renamed.

```
library/
  2026/
    2026-08-02_crete-beach-day/
      video.mp4      the original, never modified
      meta.json      title, description, date, tags, people, authors (created for you if missing)
      history.json   who changed those details, when, and from what
      thumb.jpg      poster image (generated if missing; replace it with your own anytime)
      storyboard.jpg 100 small frames through the video, 10 to a row, for the seek bar (generated)
      comments.json  comments, likes, view count
      web.mp4        only if the original doesn't play in every browser (see below)
      faces.json     the faces in it, who they are and when they're on screen (with face recognition on)
      faces.jpg      those faces side by side
  playlists.json     playlists (title, owner, private/family, videos by folder name)
  people.json        profiles of the people in the videos (bio, birthday, linked account)
  people/maya.jpg    their photos
  .trash/            videos you removed in the app (MiTube never deletes anything)
```

- One folder per video. The folder name must be unique; `YYYY-MM-DD_some-title` is recommended, and
  the date and title are taken from it when `meta.json` is created.
- How you group folders (by year, by event…) is up to you; MiTube searches the whole tree.
- A folder with **several videos** and no `meta.json` (a copied phone backup, say), or videos placed
  straight in `library/`, isn't shown yet: it appears in the admin's **Inbox**, where *Split* gives
  each video its own folder named after its filming date (inside the same folder, or in its year
  folder for `library/` itself). The files themselves aren't changed.
- Folders starting with `.` are ignored.
- `meta.json` is plain, human-editable JSON:

```json
{
  "title": "Crete — first day at the beach",
  "description": "Sand everywhere, a jellyfish scare…",
  "date": "2026-08-02",
  "tags": ["holiday", "summer"],
  "people": ["Maya", "Leo"],
  "authors": ["Dad"],
  "video": "video.mp4"
}
```

`date` says as much as is known, so an old film never gets a day nobody remembers:

| `date` | means |
| --- | --- |
| `"2026-08-02"` | that day |
| `"1997-12"` | sometime in December 1997 |
| `"1990"` | sometime in 1990 |
| `"1985/1992"` | sometime from 1985 to 1992 (any two of the above, the ISO 8601 way) |

A video is sorted and filed under its first possible day (`1985/1992` under 1985 and the 1980s). A
search for a time ("1990", "Christmas") finds it only when all of its date fits, and only an exact
day takes part in *On this day* and trips. You can type any of these forms in the app, or
`1985-1992` and `1990s`.

When `meta.json` is created, the date is read from the names: a full date anywhere
(`VID_20250714_101500.mp4`), or a month, year, decade or years at the start of a name or as a word
of its own (`1990 Sledging.mp4`, `1985-1992 Garden films.mp4`, `Christmas 1997.mp4`; not `IMG_1997.MOV`,
a camera's counter). Failing that, a folder named only a date gives it (`1990/`), and then the
file's age.

`duration`, `width`, `height`, `videoCodec`, `audioCodec` and `added` are filled in automatically,
and so is what the camera recorded, when it did:

- the **filming date**, when the names don't give one, or to make a vague one exact when it falls
  inside it (a phone clip in a `1997` folder). A digitized film's file says when it was digitized,
  which never replaces the year you gave it. iPhones store the local
  time, so a clip filmed just after midnight lands on the right day. Old AVCHD camcorders (`.MTS`)
  are read too;
- `camera` (`"Apple iPhone 15 Pro"`, `"GoPro"`, `"Sony"`);
- `location` (GPS, as recorded) and `place`, the town it was filmed in (`"Chaniá, Greece"`): the
  nearest, unless one several times bigger is about as close (Funchal, not the parish next door).
  Places are looked up offline in a built-in list of towns over 15,000 people, from
  [GeoNames](https://www.geonames.org) (CC BY 4.0). Nothing leaves your server.

Place and camera are searchable, and link to every video from the same place or camera.
Search ignores accents: `nadal` finds *Nadal*. `probed` notes which version of MiTube read the
file, so newer versions can re-read it once to fill in what they learned. When nothing tells when a
video was filmed (a digitized film, say), `date` is the file's age and `"dateGuessed": true` says so:
it's not used for titles, and a date from the camera or from you replaces it.
`"downloadable": true` lets family members download the video (see below).
`"subtitlesEdited": true` says someone fixed lines of the subtitles by hand (see [Subtitles](#subtitles)),
so *Redo subtitles* on the Tasks page leaves them as they are.
`titleModel` and `descriptionModel` name the AI model that wrote the title or the description (see
[Suggested titles and descriptions](#suggested-titles-and-descriptions)); each goes once someone
changes that text, which is then theirs. A description from before `descriptionModel` counts as
someone's. `checksum` is the original's fingerprint: `sha256` (what `sha256sum video.mp4` prints), its `size`
and when it was `taken`, so a file that changed or was damaged can be found (see
[Checking files for damage](#checking-files-for-damage)).

**Chapters**, the YouTube way: lines like `0:00 Arrival` in the description become chapters, as long as
there are at least two and the first is `0:00`. Any timestamp in a description or comment is a link
that jumps the video there.

**The player** works like YouTube's: the seek bar is split at the chapters and shows the frame and
chapter under the pointer, the gear opens playback speed (0.25× to 2×), quality (when the video has
a 720p copy) and subtitles, and there are buttons for volume, subtitles, picture in picture and full
screen. Keys: `k` or space play, `j` `l` jump 10 s, arrows 5 s and volume, `0`–`9` jump to that
tenth, `m` mute, `c` subtitles, `<` `>` speed, `f` full screen. On a phone a tap shows the controls
and a double tap on either side skips 10 s. Quality, volume and subtitles are remembered on each device.

Comments, likes and view counts are saved next to the video as `comments.json`, so they become part
of the archive. Each entry stores the person's name as well as their ID, so the file still makes
sense without MiTube.

**History:** each change to a video's title, description, date, tags, people, who filmed it and
whether family can download it is kept next to it in `history.json`: when, who, and the field before
and after, as `meta.json` writes it (a title with `autoTitle` and `titleModel`, a description with
`descriptionModel`, a date with `dateGuessed`):

```json
{
  "changes": [
    {
      "id": "h_3f9a0c1d2e3f4a5b",
      "at": "2026-12-10T14:03:00Z",
      "by": { "kind": "ai", "model": "qwen2.5vl:7b", "runs": ["run_8c1e05d2a9b4f761"] },
      "field": "title",
      "old": { "title": "Christmas 1996", "autoTitle": true },
      "new": { "title": "Unwrapping the red bike", "autoTitle": true, "titleModel": "qwen2.5vl:7b" }
    }
  ]
}
```

`by` is a person (`"kind": "person"`, their `account` ID and their `name` then), an AI (`"ai"`,
its `model`, the task `runs` it did it in and, for a suggestion someone accepted in the Inbox as the
AI wrote it, their `account` and `name`) or MiTube (`"mitube"`): what it changes by itself in a
video it had read before, such as a date from the camera when a newer MiTube reads the file again, or
the people whose faces were named. What MiTube fills in for a new video isn't listed; the details an
upload was given are, without `old`. Lines of the subtitles fixed by hand are listed too, as a change
of `"field": "subtitles"` from one file to the other, with how many `lines` were fixed; it can't be
restored. The 200 newest changes are kept.

### The data folder

`data/` holds things that belong to the *installation*, not the memories:

```
data/
  auth.json            accounts, sessions, invites, guest links (mode 0600, secrets hashed)
  progress/<user>.json where each person stopped watching
  search/<model>.bin   fingerprints of the videos' frames, for search by what's in the picture
  sources.json         settings for each source (see below)
  sources/<video>/     MiTube's files for a source video: meta.json, thumb.jpg, comments.json, web.mp4
  suggestions.json     the AI's titles and descriptions waiting for review in the Inbox
  tasks.json           Tasks page: settings, task runs (unfinished, and the last 100), how long jobs take
```

**Backup** means copying the library folder (and `data/` if you want to keep accounts, or comments on
videos from sources): `rsync -a library/ /mnt/backup/library/`, restic, Borg, or a USB drive.
Everything stays readable without MiTube: standard video files, JPEGs and JSON. A backup copies a
damaged file as faithfully as a good one, so keep older versions (restic and Borg do), and check
your files for damage now and then, while a good copy still exists.

### Checking files for damage

Disks fail quietly. MiTube notes a fingerprint of each original (`checksum` in its `meta.json`), and
can read the files again to see if they're still the same. Two tasks on the Tasks page do it:

- **Fingerprint originals** reads the videos that have no fingerprint yet. New videos get theirs on
  their own soon after they're added (an upload's is taken as it arrives), so this is for the
  videos you had before. It reads every file once: let it run in the quiet hours.
- **Check files for damage** reads the originals again and lists those that changed or are missing.
  It changes nothing, and skips videos without a fingerprint. Restore a changed file from a backup,
  or, if you replaced it on purpose, accept the new one: *Accept the new file*, next to each video
  the check lists in History, forgets the old fingerprint and takes a new one. A missing file's
  fingerprint is kept, to check the copy you restore.

Reading files runs at a low priority, one file at a time, beside the copies MiTube makes.

Fingerprints also find the same file in more than one place. The Inbox lists them under **Possible
duplicates**, with each copy's thumbnail (it plays that copy, to compare them), folder and size:
move the copy you don't want to the trash, or hide a source's copy.

## Adding and editing videos

Admins can upload from the browser with the camera icon in the top bar, or drop files straight into
`library/` and start *Look for new files* on the Tasks page.

- **Uploads** go in 8 MB chunks with automatic retries, so a flaky connection or a reverse proxy's
  upload size limit doesn't break big files. You can fill in the details while a file uploads and
  keep browsing; a small tray shows progress. Don't close the tab until uploads finish.
- **Filming date:** if the camera recorded when a clip was filmed (phones do), that date is used
  unless you change it. The folder becomes `library/<year>/<date>_<title>/`.
- **Titles nobody typed** come from the file or folder name when it's made of real words. Camera
  names like `DS9100A0`, `IMG_4821` or `VID_20250714_101500` say nothing, so MiTube uses the
  folder the video is in ("2009 Crete holidays" → *Crete holidays*), or else when and where it was
  filmed: *Christmas Eve 2002 · Sitges*, *Semana Santa 2009*, *14 July 2009*, in `MITUBE_LANGUAGE`.
  Such titles are marked `"autoTitle": true` and improve once the camera's date and place are
  known; editing the title ends that. Existing libraries are re-titled the same way once.
- **Editing** (*Edit* on any video) changes `meta.json` and adds to `history.json`, nothing else.
  The folder keeps its name, so links, comments and guest links keep working. You can pick the
  thumbnail from any frame, or upload a picture.
- **History**, on the edit page, lists the changes, newest first: what changed, who changed it and
  when. *Restore* puts a field back as it was before a change, as a change of your own. It's offered
  on the newest change of each field, so you go back one step at a time. A task run's changes (an
  AI's titles, say) can be undone together; a field someone changed since is left as it is.
- **Remove** moves the folder to `library/.trash/`. Empty it yourself when you're sure.

### Sources: videos that live elsewhere

A **source** is a folder MiTube reads but never writes to: a NAS share, a USB disk, the folder your
video editor exports to, a phone backup. Each subfolder of the sources folder is one source, named
after it. In Docker, mount them under `/sources`, read-only:

```sh
docker run … -v /mnt/nas/videos:"/sources/Old NAS":ro -v /media/usb:/sources/USB:ro mitube
```

Outside Docker the sources folder is `./sources` (`-sources` / `MITUBE_SOURCES`); a symlink to a
folder works too.

- **Any layout works:** every video file in a source is one video, titled and dated from its file
  name or the date the camera recorded. Folders starting with `.` are skipped.
- **Nothing is written to the source.** MiTube keeps its own files for a source video (details,
  thumbnail, comments, web copy) in `data/sources/<video>/`.
- **New videos wait in the Inbox** (sidebar, admins only) until you *Publish* or *Hide* them, so the
  feed stays curated. Click a thumbnail to preview. *Publish all* handles a big first batch.
- **Settings** per source (the pencil next to it in the Inbox): show new videos right away instead of
  waiting for review; skip videos shorter than 10 s, 30 s, 1 or 3 minutes; or use only some
  subfolders (e.g. `Exports`).
- **Import** copies a video into the library as a normal folder, with its details, comments and
  playlist places, so it's archived with the rest even if the source goes away.
- **Hide** (or *Remove* on the edit page) takes it out of MiTube: it isn't shown, MiTube does no more
  work on it (copies, faces, subtitles, AI) and it no longer counts as a duplicate. Nothing is
  deleted, and *Show … videos you hid* in the Inbox can put it back.
- An **unplugged disk** shows as *Not found*: its videos disappear until it's back, and nothing
  about them is lost. Moving or renaming a file in a source makes it a new video, though.
- Home has a *From …* chip per source.

### Videos that browsers can't play

The original is never touched. When it won't play in every browser, MiTube makes `web.mp4` next to it
in the background, one video at a time. Until then, the watch page says it's being prepared.

| Original | What MiTube does |
|---|---|
| H.264 / VP9 / AV1 in .mp4 / .webm | nothing, plays as-is |
| H.264 in .mov / .mkv | repackages to .mp4 (seconds, lossless) |
| HEVC (iPhone), MPEG-4, AVI, … | converts to H.264 1080p; iPhone HDR is tone-mapped so colours look right |

Browsers stream `web.mp4`; *Download* always gives the original. `web.mp4` can be deleted any time
(it's re-created) and doesn't need backing up.

Videos bigger than 720p also get `lite.mp4`, a 720p copy that is a third of the size or less, made
the same way in the background. The player's quality menu offers it, for a phone on a slow connection.
Set `MITUBE_TRANSCODE=off` to never make copies of either kind.

## Watching together

- **Playlists:** anyone can use *Save* under a video to add it to a playlist or start a new one.
  Each playlist is **Private** (only its owner sees it, admins included) or **Family** (everyone
  signed in sees it). New playlists are Private for family members and Family for admins. Owners
  reorder, rename and delete their own; admins can also tidy Family playlists (but not make them
  private). *Play all* plays on to the next video automatically.
- **People:** everyone tagged in a video gets a page with their videos. The sidebar shows the five
  people in the most videos; *Show all* opens the People page. A profile has a photo, a bio and an
  optional birthday, which shows their age in each video ("Maya (5)"). Admins can link a profile to a
  family account: that person's photo then appears next to their comments, their profile lists their
  recent comments, and they can edit their own profile. Admins edit any profile.
- **Renaming and merging:** names are typed on each video, so a typo ("Grandama") quietly becomes a
  second person. On a person's page, admins can *Rename* them, which changes the name on every
  video, those waiting in the Inbox or hidden too (as people in it and as who filmed it), on their
  faces and on their profile, photo included; or *Merge* them *into* someone else: their videos and
  faces get the other name (once, on a video that had both), and the other person's profile is
  kept, taking what it lacks (photo, bio, birthday, linked account) from theirs. A merge can't be
  undone in one step, so it asks first. Renaming someone to the name they have makes the other
  ways it's written ("maya" for "Maya") the same. Each video's history shows who renamed what. If
  a rename stops part way (a full disk, a damaged `history.json` or `faces.json`), it says what's
  left and, for a damaged file, which video's; trying again finishes it.
- **Filmed by:** the person behind the camera is the one who never appears. A video can list several
  authors (who shot it, who edited it); they are shown under the video, found by search, offered as a
  filter, and listed on the People page even if they are in no video. Their page shows both what
  they appear in and what they filmed.
- **The home page** is for exploring rather than picking up where you left off:
  - **A random memory**, more often one nobody has watched yet; *Another one* picks again.
  - ***Christmas* through the years:** an occasion on today or within a week, or else the summer,
    or else the month (*October through the years*), whichever was filmed in at least two years.
  - **On this day:** videos filmed on today's date in earlier years, or within a week either side
    if there are none on the exact day.
  - **Year by year:** how much was filmed each year; a bar opens its year.
  - **People**, with birthdays in the next month first, and for the first birthday in the next two
    weeks, a video from each year of that person's life with their age on it.
  - **Nobody has watched these yet**, **days worth reliving** (events) and **just added** (in the
    last 30 days).
- **Events** group videos three ways. *Events* in the sidebar lists them; an event plays in the
  order it was filmed: *Play all*, or any of its videos, plays on through the rest, with the list
  beside the video, as a playlist does.
  - **Birthdays** (*Maya turns 6*): a video of someone filmed within three days of their birthday,
    or one whose title says it's a birthday and names them. One video is enough.
  - **Occasions** (*Christmas 2009*): two or more videos from the same occasion and year, known
    from the day filmed or, when the date is vague, from the title, folder or tags ("Nadal 1996").
    Months and seasons don't count.
  - **Trips and outings** (*Chaniá · 1–4 August 2026*): three or more videos filmed a day apart at
    most, in the same country.

  The same videos don't show twice: a trip named after an occasion joins it, an occasion inside a
  trip is left to the trip, and a trip or occasion that is exactly a birthday is left to the
  birthday. Events aren't stored: they follow dates, titles and birthdays, so edits regroup them.
- **Search finds words**, or their start, and needs every word you type: *mar* finds *Mar* and
  *Mariona*, not *tomar*; *aniversari* finds *L'aniversari*, and *Maya's* finds *Maya*. Accents and
  capitals don't matter. The best matches come first: in the title, then the people, tags and place,
  then the description, who filmed it and the camera, then what's said; a whole word counts more
  than its start. A video found by what's said in it (some of the words aren't in its title, people,
  tags, place or description) shows *Said at 23:10*, the first line of its subtitles that says the
  most of them, and opens there.
- **Filters** narrow any search, or the whole library: year, people, filmed by, place, camera, tag
  and source, best match (when searching), newest or oldest first. Each list only offers what would
  still find something, with counts. The sidebar's decades open the library at that time.
- **Search understands time**, in English, Spanish, Catalan, Italian, French, German and
  Portuguese: *Christmas 2002*, *Semana Santa 2009*, *Nadal*, *Cap d'Any*, *Ferragosto*,
  *Oktoberfest 2023*, *verano 2015 playa*, *agosto 2015*. It finds what was filmed then (Christmas
  runs from 20 December to Epiphany; Easter-based dates are computed for every year), plus anything
  whose title or description says so. Accents don't matter. Occasion names follow
  `MITUBE_LANGUAGE` (`en`, `es`, `ca`, `it`, `fr`, `de`, `pt`); set `MITUBE_HEMISPHERE=south` if
  summer is in December where you live. The list lives in `internal/calendar/occasions.go`.
- **Downloads are off by default.** Admins can always download; family members see *Download* and
  *Save for offline* only on videos an admin marked *Let family download* (Edit or Upload). The server
  enforces this for the original file. Guest links have their own download setting.
- **Save for offline** (in the ⋯ menu) keeps a video in the browser, so it plays, seeking included,
  with no connection, e.g. on a plane. Saved videos are listed under *Saved offline*. This needs HTTPS
  (or `localhost`), and signing out removes them from the device.

## The Tasks page

MiTube does most work by itself as videos arrive: web copies, seek previews, thumbnails and, when
set up, faces. The Tasks page (admins, in the profile menu) shows that work and starts more of it
for many videos at once.

- **Running now:** each task run with its progress, and each queue of work (web copies, faces,
  subtitles…) with what it's doing and about how long is left. Pause, resume or cancel any of
  them, pause everything at once, or retry what failed. When the service faces or picture search
  need fails, their queue pauses and says so, rather than failing each video in turn; it goes on
  by itself once the service answers again (MiTube asks every 15 minutes), or on *Resume*.
- **Start a task:** look for new files; make web copies, small copies, seek previews or missing
  thumbnails; fingerprint originals or check them for damage; find faces or scan them again; make or
  redo subtitles; suggest titles and descriptions, or redo the AI's; index pictures for search. Pick
  all videos, a year, a person or a source, and for some tasks whether to redo what's already there.
  Before you start, it says how many videos that is (and how many it skips) and about how long it
  takes, and for AI tasks which service gets the video data. A task whose service isn't set up is
  greyed out, with the reason.
- **History:** the last 100 finished runs, who started them, which videos failed and why, and the
  notes a run left on videos worth a look, each linking to its edit page. *Retry failed* tries the
  failed ones again. *Undo* on a run of AI titles puts back what it changed, except what was
  changed since, and lists those videos.
- **Settings:** how many heavy jobs (copies, seek previews, faces, sound for subtitles) run at once,
  quiet hours (tasks started here only run then, say overnight; new videos are still handled right
  away), and how often to look for new files.

Runs are kept in `data/tasks.json`, so an unfinished one goes on after a restart, once the library
has been read; one whose task is no longer set up stops, saying why. Open pages update by
themselves while work goes on.

## Optional AI

MiTube bundles no AI models. Features below switch on when you point MiTube at a service: one with
an OpenAI-compatible API (on your own hardware or in the cloud) for subtitles and titles, and
Immich's machine-learning service for faces and for searching what's in the pictures. Without them,
everything else works.

### Subtitles

```sh
MITUBE_TRANSCRIPTION_API_ENDPOINT=http://whisper:8000/v1   # where /audio/transcriptions lives
MITUBE_TRANSCRIPTION_API_KEY=…                              # if the service needs one
MITUBE_TRANSCRIPTION_API_MODEL=whisper-1                    # the default; e.g. Systran/faster-whisper-large-v3-turbo
MITUBE_TRANSCRIPTION_LANGUAGES=es,ca,en                     # optional: the languages spoken in your videos
```

- **Admins** use *Make subtitles* on a video's edit page, or on the Tasks page for many videos with
  sound and no subtitles. Videos are done one at a time, in the background.
- The result is `video.<language>.vtt` next to the video: standard WebVTT, picked up by VLC and
  other players too. The player offers it as captions, and **what's said becomes searchable**.
- **Transcript:** *Transcript*, next to *Like* on a video with subtitles, lists what's said line
  by line with its time, next to the video (under it on a narrow screen). A line plays the video
  from there; as it plays, the line being said is marked and kept in view, unless you scrolled the
  list in the last few seconds. Its search box keeps the lines that say something, whatever the
  accents.
- **Fixing lines:** admins get *Edit* in the transcript to fix the words of any line; its times stay,
  and a line left empty is taken out. Saving writes the subtitles under a new name,
  `video.edit1.es.vtt` (then `edit2`…), as MiTube writes WebVTT (each line on one row, without
  styling or positions), marks them `"subtitlesEdited": true` in `meta.json`, removes the old file
  and lists the fix in the video's history.
- Only the sound is sent, as a small speech-quality copy (about 7 MB an hour). The edit page names the
  service it goes to.
- Whisper invents words over music and noise ("Thanks for watching", often in Japanese or Russian).
  MiTube drops each line Whisper itself isn't sure of (where people talk over each other, fewer
  lines beat made-up ones), its typical made-up lines and sound notes (`*music*`). A video with
  nothing left gets an empty subtitle file, so it isn't sent again.
- Whisper guesses the language from the first 30 seconds, so a video that starts with music can come
  out in the wrong language, even translated. With `MITUBE_TRANSCRIPTION_LANGUAGES`, a guess outside
  that list is redone in each listed language, and the likeliest is kept. If one still comes out
  wrong, its edit page can redo it in the language you pick.
- *Redo subtitles* on the Tasks page makes them again for many videos at once, in a language you
  pick or the one Whisper hears: all that have subtitles, or only those that say something and were
  made before 9 Dec 2026, when MiTube began dropping each line Whisper isn't sure of (going by the
  `.vtt` file's date). The estimate says how many hours of sound it sends. The old subtitles stay
  until the new ones are made. If nothing clear is left, the subtitles become empty, as the old
  lines were noise too, and the task's notes list those videos. Subtitles someone fixed by hand
  stay as they are, even when they're fixed after the task started, and the estimate says how many
  it skips. To redo one of those, use its edit page, which asks first.
- Services that work: [speaches](https://speaches.ai) (faster-whisper; `large-v3-turbo` is fast and
  good with Spanish and Catalan), whisper.cpp's `whisper-server` started with
  `--inference-path /v1/audio/transcriptions --convert`, LocalAI, OpenAI itself with `whisper-1`, or
  [NanoGPT](https://nano-gpt.com) (`https://api.nano-gpt.com/v1`, model `Whisper-Large-V3`, about
  $0.003 a minute). The service must support `response_format=verbose_json` (timings).

### Suggested titles and descriptions

```sh
MITUBE_LLM_ENDPOINT=http://ollama:11434/v1   # where /chat/completions lives
MITUBE_LLM_KEY=…                             # if the service needs one
MITUBE_LLM_MODEL=qwen2.5vl:7b                # must understand images: qwen2.5vl, gemma3, llava, gpt-4o-mini…
```

- The model gets eight small frames from the video, each with its time, the clearest face of each
  person the faces found (with their name), what's said with times (from the subtitles), and what
  MiTube knows: the date and occasion, the file and folder name, the title someone wrote, the place,
  who's in it (with their age, from their birthday, and how long they're on screen), who filmed it,
  the tags, the description, and the titles of other videos from that day. It answers with a title,
  a description and tags, in `MITUBE_LANGUAGE`.
- Titles follow archivists' advice for home movies: a title names the video in a few words, the
  main action rather than a list of who's there (that's shown next to it), with a name only when
  the video is about that person ("Nora's 6th birthday piñata").
- On a video's edit page, *Suggest title, description and tags* shows a suggestion; *Use all*, *Use
  title* or *Use description* fill in the form, and nothing changes until you save.
  Saved, what you used is yours.
- On the Tasks page, *Suggest titles and descriptions* does the videos whose title MiTube made up
  from their date or file name, or that have no description, but not those whose suggestion still
  waits in the Inbox; *Redo AI titles and descriptions* does again what an AI wrote that nobody
  changed since. Each run either sends its suggestions to
  the Inbox for review (the default) or applies them directly. Either way, a title someone wrote and
  a description someone wrote or changed are never replaced; `"titleModel"` and
  `"descriptionModel"` in `meta.json` record which model wrote them.
- **Review in the Inbox:** *Review AI suggestions* shows each video's title and description now and
  as suggested, with the tags it would add. Click the thumbnail to watch the video there, with the
  suggestion next to it. *Accept* takes it as the AI wrote it, *Edit* lets you change it first,
  *Reject* throws it away, and *Accept all on this page* accepts what's shown. In the video's
  history, what you accepted as it was is the AI's, accepted by you; what you rewrote is yours. If
  someone changed the title or description since the suggestion, it says so and won't accept the
  AI's text over it: edit it or reject it.
- A video has one suggestion at a time, the newest: a redo replaces it, whether it sends its own
  for review or applies it directly. Suggestions wait in `data/suggestions.json`, so they
  survive a restart; a video moved to the trash takes its suggestion with it. Tags are only added
  on review, never directly.
- Frames, faces, what's said and facts go to the configured service; the edit page and Tasks page
  name it. With a cloud service, that means pictures from your videos leave your server.

### Faces

```sh
MITUBE_FACES_ENDPOINT=http://immich-machine-learning:3003   # Immich's machine-learning service
MITUBE_FACES_MODEL=buffalo_l                                # the default, as in Immich
```

- MiTube finds the people in every video and learns who's who, the way Google Photos and Immich
  do, entirely on your server. The face detection is done by Immich's `immich-machine-learning`
  container: MiTube sends it frames and keeps the results. If you already run
  [Immich](https://immich.app), point MiTube at that container (same Docker network, port 3003).
  If not, run just that one container next to MiTube; the CPU image needs no GPU:

  ```yaml
  immich-machine-learning:
    image: ghcr.io/immich-app/immich-machine-learning:release
    volumes: [model-cache:/cache]   # the face model, downloaded once (about 300 MB)
  ```

- Scanning runs by itself in the background, one video at a time: a frame every 2 seconds, about 7
  seconds per minute of video on a 16-core PC, so 100 hours take a night. New videos are picked up
  every 15 minutes. A damaged file waits until you start *Find faces* on the Tasks page, but one
  that failed only because the service was down is tried again in the next round. Each video gets `faces.json` (each face's
  signature, and when it's on screen: `"spans": [[12, 20], [95, 99]]`, in seconds) and `faces.jpg`
  next to it. A video's page shows who is on screen when; videos scanned by older versions show each
  person from their first sighting to their last, until they're scanned again.
  Changing `MITUBE_FACES_MODEL` doesn't scan anything again: videos scanned before keep their faces
  and names, and only new videos use the new model. Faces from different models are never compared
  (their signatures mean different things), so someone named in older videos is named again once in
  newer ones.
- *Scan faces again* on the Tasks page scans videos already scanned, by default only those scanned
  before on-screen times were kept (`faces.json` version 2), so their pages say who is on screen
  when. It keeps what was decided: each face found takes over the name, "not them" or hiding of the
  same face before (alike, and on screen at the same time). A named face it doesn't find again is
  kept as it was, and the task's notes list those videos ("Kept Ana's face from the old scan: no
  new face matched it."): the scan may have found her as another face, worth naming on the video's
  edit page. A video is scanned again with the model it was scanned with. To start a video afresh,
  without its names, delete its `faces.json`.
- A scan numbers the faces anew, so each one gets its own stamp (`"scan"` in `faces.json`). A
  naming or an undo from a page opened before the video was scanned again is refused, rather than
  given to whichever face has that number now: reload the page and do it again.
- **Faces** (sidebar, admins) shows the same face across videos as one group. Name a group once:
  every face in it is confirmed, the name joins those videos' **people** in `meta.json`, and MiTube
  then offers the faces that look like that person as *Is this Maya?*: confirm them all in one go,
  and untick the odd one out (it won't be offered as Maya again). Press Enter to save and the next
  group opens. *Hide* drops strangers; every decision can be undone from the message that follows.
- Names you've already typed on videos help: a group mostly found in videos tagged *Leo* is offered
  as *Leo?*.
- Two faces the scan kept apart in one video are never put together, so siblings who look alike
  don't end up in one group.
- With a **birthday** on someone's profile, faces in videos filmed before it aren't offered as them
  (a vague date counts by its last day; a date that's only the file's age doesn't count). *Is this
  Maya?* keeps them behind *Show … from before Maya's birthday*, in case a date or the birthday is
  wrong. Naming a face by hand always works.
- A video's edit page shows its faces too: click one to name it.
- Only frames go to the service, and only that service: nothing leaves your network unless it does.

### Search by what's in the picture

```sh
MITUBE_FACES_ENDPOINT=http://immich-machine-learning:3003   # the same service as for faces
MITUBE_SEARCH_MODEL=XLM-Roberta-Large-ViT-H-14__frozen_laion5b_s13b_b90k
```

- Search then also finds videos by what they show: *the sea*, *a red bus*, *nieve*, *birthday cake*,
  in any language the model knows. Immich's machine-learning container does the looking, with a CLIP
  model, as Immich's own smart search does: MiTube sends it frames and the words searched for, and
  gets back fingerprints, which are alike when the words describe the picture. The service's address
  also turns on faces; setting the model without it stops MiTube at startup.
- Models: `XLM-Roberta-Large-ViT-H-14__frozen_laion5b_s13b_b90k` understands many languages and
  finds the most; on a small machine, `XLM-Roberta-Base-ViT-B-32__laion5b_s13b_b90k` is much lighter
  and still multilingual. English-only models such as `ViT-B-32__openai` work for English searches.
  The container downloads the model the first time it's asked for it.
- Indexing runs by itself in the background, one video at a time, and new videos are picked up every
  15 minutes. It looks at a frame every 5 seconds (every few more on tapes over an hour), but skips
  one that looks like the last one kept, so a still shot costs one fingerprint. *Index pictures* on
  the Tasks page does it now, for a year, a person or a source, or does it again.
- The fingerprints live in `data/search/<model>.bin` and in memory: about 20 MB per 1,000 videos of
  three minutes with the base model, 40 MB with the large one. A search compares the words with every
  frame. Changing `MITUBE_SEARCH_MODEL` starts a new file and indexes everything again; delete the
  old file once you're happy. The file is named after the model with anything but letters, digits,
  `.`, `_` and `-` made `_`, so two models whose names differ only there (`a/b` and `a_b`) can't
  share `data/search`. If the file can't be used, search by pictures is off and the Tasks page says
  why; move the file away and restart MiTube to index everything again.
- Results: videos whose pictures show it come after those whose words match, with *Seen at 1:23*,
  which opens that moment. Filters apply to them too, and a time in the search counts: *the sea
  2015* looks for the sea in videos from 2015.
- How alike a frame must be to count was tuned on home movies with the base XLM-Roberta model: a
  match scores clearly above what the same words score on an average frame, and not far below the
  best match. Other models may find a little more or less.
- If the service doesn't answer, search still finds videos by their words, and says the pictures
  weren't searched. Immich unloads a model after 5 idle minutes, so the first search after a while
  waits for it to load again; `MACHINE_LEARNING_MODEL_TTL=0` on the container keeps it loaded.
- Only frames and the words searched for go to the service.

## Family & guests

- **Family accounts:** an admin creates an invite link (*Family & sharing → Invite*). It works once
  and expires after 7 days. The person picks a name and a password. If someone forgets their
  password, the admin creates a reset link the same way.
- **Admins** can invite people, share guest links, rescan the library and delete any comment.
  **Family** members can watch, comment, reply, like and edit their own comments.
- **Guest links** share one video, or one playlist, with someone who has no account (*Share → Create
  guest link* on a video, or *Share* on a playlist's page):
  - The token is 256 random bits. Only a SHA-256 hash is stored, so a leaked `auth.json` reveals no
    working links.
  - Every link must expire (1 day to 1 year). Admins can switch a link off at any time, and that
    takes effect immediately, even mid-video. Guest sessions also expire after 24 hours.
  - An optional PIN (4–8 digits, stored as a PBKDF2 hash) locks for 15 minutes after 5 wrong tries.
    Guessing is also rate-limited per IP address.
  - A guest sees only that video's (or those videos') title, date and description. No people, tags,
    comments, file paths, other videos or library API. Subtitles that say something come along,
    off until the guest turns them on; the transcript stays with the family.
  - A playlist link follows the playlist: adding a video shares it, and removing a video (or deleting
    the playlist) takes it away immediately. Admins can only share playlists they can see.
  - Downloading is off by default (the button is hidden). A determined guest can still save a video
    they're allowed to stream, so only share what you're comfortable with.
  - `Referrer-Policy: no-referrer` and a strict CSP are sent on every page, so links can't leak to
    other sites.
- **Locked out?** If no admin can sign in, run `docker compose exec mitube mitube reset-password <name>`
  (or `docker exec mitube mitube reset-password <name>`) on the server. It prints a one-hour, single-use link to choose a new password.
- Passwords use PBKDF2-SHA256 (600,000 iterations) from Go's standard library. Sign-in is
  rate-limited, and state-changing requests from other sites are rejected.

## Develop

Requirements: Go ≥ 1.24, Node ≥ 20, ffmpeg.

```sh
make sample   # generate a fake library of test clips in ./dev-library
make seed     # a full demo in ./seed: clips, Inbox items, accounts, playlists, comments, a guest link
make seed BULK=20000   # …plus 20,000 extra videos (hard links: plays, ~no extra disk)
make dev-seed # make dev on the demo; every account's password is "mitube-demo"
make demo     # real footage in ./demo: old home movies, phone clips with speech (~600 MB; downloads cached)
make dev-demo # make dev on it; with MITUBE_TRANSCRIPTION_API_* and MITUBE_LLM_* set, try the AI features
              # Your own test clips (e.g. YouTube links) go in demo/clips.json, kept out of git
make dev      # Go API on :8080 + Vite hot reload on http://localhost:5173
make run      # production build, served on :8080
make test     # Go tests, including the guest-link security tests
cd web && npm test   # web helpers (dates, ages, links) with Node's own test runner; needs Node ≥ 22.15
```

```
main.go                     entry point (serve | scan)
internal/library/           folder scanning, meta.json, search, uploads, edits, web copies (ffmpeg)
internal/auth/              accounts, sessions, invites, guest links, rate limiting
internal/social/            comments.json (comments, likes, views) per video folder
internal/progress/          where each person stopped watching
internal/playlists/         playlists.json
internal/people/            people.json and profile photos
internal/usererr/           errors whose message is meant for people
internal/atomicfile/        crash-safe file writes and moves across disks
internal/jobs/              background queues that never block their callers, sharing one scheduler
internal/tasks/             the Tasks page: task runs, their history and settings (data/tasks.json)
internal/randid/            short random IDs
internal/server/            JSON API, range-request video streaming, embedded UI
web/src/ui/                 the component library (tokens.css + one .svelte file per component)
web/src/parts/              feature pieces built from ui/, which know the app (comments, uploads,
                            details form, guest links, top bar, sidebar, player)
web/src/pages/              pages, built only from ui/ and parts/
web/src/lib/                router, player, API client, small state modules
web/public/                 PWA manifest, icons, service worker
```

The design system is documented live at **/styleguide** while developing (`make dev`; admins: account menu). Release builds leave it out.

### Conventions

Keep it small and boring. Before adding something, check whether a helper already exists.

- **Go:** no third-party dependencies; the standard library plus ffmpeg is enough.
  - One package per concern (`library`, `auth`, `social`, `progress`), and one file per topic inside it.
  - Files on disk are written with `atomicfile` (`Write`, `Create`, `Move`), never by hand.
  - Slow work goes on a `jobs.Queue`: `Add` never blocks, and a video is queued once however often
    it's asked for. Don't use a buffered channel as a queue. Queues are made on the library's
    scheduler (`lib.Jobs().New`), as `jobs.Heavy` when their work is mostly ffmpeg, so heavy jobs
    across all queues stay within the Tasks page's limit; a light job runs one heavy step with
    `Queue.Heavy`. A new kind of task is an entry in `tasks/catalog.go`.
  - Slow steps (hashing, ffmpeg, reading an upload) happen before a lock is taken, not under it.
  - Errors meant for people are `usererr.Error` / `NotFound` / `Forbidden`; handlers report errors with
    `fail()` and answer with `writeJSON()`, `reply()` (the value, or the error) or `writeErr()`
    (`server/respond.go`). `page()` reads `?offset` and `?limit`; `videoOr404()` finds the video.
  - The server gets its stores through `server.Deps`. Permission checks take the `*auth.User` and
    live next to the data (`Playlist.EditableBy`, `Person.EditableBy`).
  - Rate-limited endpoints start with `s.throttle()`.
  - IDs for new records come from `randid.New`; a name compared whatever its case, with
    `library.ContainsFold`.
- **Frontend:**
  - `ui/` holds the generic components, styled only with `tokens.css` variables (colours too: add a
    token, don't write a hex). They know nothing of sessions, stores or routes. Settings-style
    lists are `<ul class="rows">` of `ListRow`s.
  - `parts/` holds feature pieces built from `ui/`; `pages/` only compose the two.
  - Shared logic lives in `lib/`: `router` (`watchUrl`, `editUrl`, `playlistUrl`, `filterUrl`, `setTitle`),
    `api` (every endpoint; pages don't build URLs by hand), `store` (`libraryChanged`), `live` (the
    one event stream, let go while the tab is hidden: `watchVideo`, and tasks and Inbox counts for
    admins; nothing polls), `format` (dates, `plural`, `timeParts`, `chapters`), `storage` (per-device
    settings), `people` (`personOf`, `ageAt`, `nextBirthday`), `fetching` (`appendUnseen` for pages of
    a list that can reorder, `oneAtATime` for fetches news asks for; `watchVideo` uses it;
    `backgroundSaves` for changes shown before they're saved, so a late fetch can't undo them), `details`
    (`mergeDetails`: the edit form and the video changing under it), `uploads`, `player`, `playlists`,
    `offline`, `pageData` (what a page fetches: again quietly when the library changes, keeping
    what's on screen; an error to show with a "Try again" button), `pageMemory` (`keep`/`recall`: a
    page as it was left, so Back and Forward show it at once, scrolled where it was).
    `parts/VideoGrid` is the one video grid (home, person pages).
  - Feedback goes through `toast`: `showToast`, `showUndo` for what can be put back, `showError` (it
    stays until dismissed), and `showUndoWindow` for what the server can't take back, done once Undo
    has passed. What can't be undone asks first with `confirm`'s `confirmDialog`, never `confirm()`.
    Errors that belong to an open dialog show in it: a toast would wait behind it. A page with
    unsaved work calls the router's `askBeforeLeaving`.
  - A page that fetches by an id is remounted when the id changes (`App.svelte`), so a late answer
    for the last one can't show on the new one. Effects that fetch ignore answers that arrive late.
  - New pages use `<Page>` for their frame and title. New components get a section on `/styleguide`.
- **Tests:** security-relevant behaviour (access rules, tokens, PINs) gets a test in
  `server/api_test.go`; file handling and conversions go in `library/library_test.go`.

### API

All `/api` and `/media` routes need a family session, except sign-in and guest routes. Media also
accepts a guest session, but only for that guest's one video.

| Method | Path | |
|---|---|---|
| GET | `/api/auth/me` · POST `/api/auth/login` · `/logout` · `/setup` · `/join` | accounts |
| POST | `/api/guest/open` | open a guest link (with PIN); each video has `subtitlesLanguage` when its subtitles say something, for `/media/{id}/subtitles` |
| GET | `/api/videos?q=&tag=&year=&person=&source=&place=&camera=&from=&to=&event=&liked=&order=&offset=&limit=` | list / search: best match first (newest first without `q`), or `order=newest` / `oldest`; `liked=1` keeps the videos the asking user liked; videos found by what's in their pictures follow, with `seenAt` (seconds); one found by what's said in it has `saidAt` (seconds); `picturesFailed` if the pictures couldn't be searched |
| GET | `/api/videos/{id}` | one video + likes/views + related |
| GET | `/api/videos/{id}/transcript` | its subtitles as `{subtitles, version, lines: [{start, end, text}]}`, the file, a `version` of its contents and its lines, times in seconds (family only) |
| PATCH | `/api/admin/videos/{id}/transcript` | fix lines of its subtitles: `{version, lines: [{line, text}]}`, `line` counting from 0 in that version and `text` its new words (`""` takes it out); answers `{video, transcript}` (admin) |
| GET/POST/PATCH/DELETE | `/api/videos/{id}/comments[/{cid}]` | comments |
| PUT | `/api/videos/{id}/like` · POST `/api/videos/{id}/view` | likes, views |
| GET | `/api/progress` · PUT `/api/progress/{id}` | where you stopped watching |
| GET | `/api/facets?` same filters as `/api/videos` | years, tags, people, places, cameras, sources with counts, each among videos matching the other filters; `loading` while the first scan runs |
| GET | `/api/home?date=YYYY-MM-DD&pick=&unwatched=&event=` | the home page: random picks, on this day, through the years, a birthday coming up, unwatched, events, just added. The ids of the random parts shown (each repeated) keep them, as they are now and less what's gone or since watched; a part with none left is drawn again |
| GET | `/api/events[/{id}]` | events (birthdays, occasions, trips), newest first; one event |
| GET | `/api/people[/{name}[/comments]]` | people with video counts; one profile; their comments |
| PUT | `/api/people/{name}` · `/api/people/{name}/photo` | profile (bio, birthday) · photo. Admin or the linked person |
| PUT | `/api/admin/people/{name}/account` | link a profile to a family account (admin) |
| POST | `/api/admin/people/{name}/rename` | `{to, merge}`: rename someone everywhere (videos' people and who filmed them, in each video's history; faces; profile and photo), answering the person. Onto someone else's name it merges the two, refused with 409 unless `merge` is set. If it stops part way it answers 500 with what's left; asking again finishes it (admin) |
| GET | `/api/playlists[/{id}]` | playlists you can see; one with its videos |
| POST/PUT/DELETE | `/api/playlists[/{id}]` | create; update (title, description, visibility, order); delete. Owner, or admin for family playlists |
| — | `/api/admin/users`, `/invites`, `/guest-links` | admin |
| POST/GET/PUT/DELETE | `/api/admin/uploads[/{id}[/finish]]` | chunked, resumable uploads (admin) |
| PATCH/DELETE | `/api/admin/videos/{id}` | edit details, move to trash (admin) |
| GET | `/api/admin/videos/{id}/history` | `{changes}`: who changed what, newest first, each `restorable` while its field is as it left it (admin) |
| POST | `/api/admin/videos/{id}/history/{change}/restore` | put the field back as it was before the change, unless it changed since; answers the video (admin) |
| POST/PUT | `/api/admin/videos/{id}/thumbnail` | thumbnail from a frame / from an image (admin) |
| GET | `/api/admin/inbox?hidden=&offset=&limit=` | sources, folders to split, source videos waiting (or hidden) (admin) |
| POST | `/api/admin/inbox/split` · `/api/admin/inbox/decide` | split a folder; publish / hide / put back source videos, answering `{videos, ids}`: which, for an undo (admin) |
| PUT | `/api/admin/sources/{name}` | a source's settings: auto, minimum length, folders (admin) |
| POST | `/api/admin/videos/{id}/import` | copy a source video into the library (admin) |
| GET | `/api/admin/videos/{id}/checksum` · POST `/api/admin/videos/{id}/checksum/accept` | the original's fingerprint, `{checksum, status}` (`null` until there is one; the reading's job status); accept the file as it is now: forget its fingerprint and take a new one, unless the file is missing (admin) |
| GET | `/api/admin/inbox/duplicates?offset=&limit=` | files there more than once, biggest first: `{groups: [{sha256, videos: [{id, title, path, size, source, decision, waiting, thumb}]}], total}`; hidden source videos don't count (admin) |
| GET | `/media/{id}/video` · `/original` · `/thumb` · `/subtitles` | stream (web copy if any), original download, thumbnail, WebVTT subtitles |
| GET/POST | `/api/admin/videos/{id}/subtitles` | subtitles: status / make them for one video, `{language, replace}`, both optional; subtitles fixed by hand are replaced only when `replace` names their file, as they were when someone agreed to that (admin); for many, a task |
| GET/POST | `/api/admin/videos/{id}/suggest` | AI title: the suggestion / ask for one (admin); for many, a task |
| GET | `/api/admin/inbox/suggestions?offset=&limit=` | task runs' suggestions waiting for review, oldest first: `{suggestions: [{id, video, title, description, tags, model, at, changed}], total}`; `video` as it is now, an empty `title` or `description` isn't the AI's to change, `changed` what changed in the video since (admin) |
| POST | `/api/admin/inbox/suggestions/{id}/accept` | put it in its video, optionally with `{title, description, tags}` the reviewer wrote instead (an empty text keeps the video's); refused where the AI's text would replace a change made since; answers the video (admin) |
| POST | `/api/admin/inbox/suggestions/accept` · `/api/admin/inbox/suggestions/{id}/reject` | `{ids}`: accept each as the AI wrote it, answers `{accepted, skipped: [{id, title, reason}]}`; throw one away (admin) |
| GET | `/media/person/{name}/photo` | profile photo (family only) |
| GET | `/api/admin/faces` | faces: how many videos are scanned and faces named (admin) |
| GET | `/api/admin/faces/review` · `/api/admin/videos/{id}/faces` | groups of faces to name; one video's faces (admin) |
| POST | `/api/admin/faces/decide` | `{action: name\|not\|ignore, name, faces: [{video, n, scan}]}`, answers `{before}`; `{action: restore, states: before}` undoes it. Refused if a face's `scan` isn't its video's latest (admin) |
| GET | `/media/faces/{id}/{n}?scan=` | one face's picture, while `scan` is its video's latest (family only) |
| GET | `/api/live` | server-sent events (family only): `library`, `video` `{id}`; for admins also `tasks` (runs and queues, at most once a second) and `inbox` (its counts, AI suggestions waiting for review included) |
| GET/POST | `/api/admin/tasks` | the Tasks page: kinds of task, runs, queues, history, settings / start a run `{kind, scope: {type, value}, onlyMissing, options}` (admin). A run lists its first 50 failures and notes, `[{id, title, note}]`, with `failedCount` and `noteCount` |
| POST | `/api/admin/tasks/estimate` | how many videos a run would cover and about how long it takes; `skipped`: how many it can't do yet (a check, those without a fingerprint) or leaves be, as the kind's `skipping` says when it does (admin) |
| POST | `/api/admin/tasks/runs/{id}/pause` · `/resume` · `/cancel` · `/retry` | control one run (admin) |
| POST | `/api/admin/tasks/runs/{id}/undo` | put back what a finished run changed, but not fields changed since: `{restored, skipped: [{id, title, reason}]}`, `restored` counting videos (admin) |
| POST | `/api/admin/tasks/queues/{name}/pause` · `/resume` · `/cancel` · `/retry` | control one queue; `/api/admin/tasks/pause` · `/resume` pause or resume them all (admin) |
| PUT | `/api/admin/tasks/settings` | `{heavyJobs, quietHours: {from, to}, checkMinutes}` (admin) |
| GET | `/media/inbox/{id}/video` · `/thumb` | preview a source video that isn't published (admins only) |

## License

MiTube is free software under the [GNU Affero General Public License v3.0](LICENSE): you may use,
change and share it, and if you run a changed version for others, you must offer them its source.

The Docker image also contains [FFmpeg](https://ffmpeg.org) (built with
[x264](https://www.videolan.org/developers/x264.html), so under the GPL v2 or later), and Alpine Linux
packages under their own licenses. The [`Dockerfile`](Dockerfile) shows exactly which FFmpeg release
is downloaded and how it is built; its source is at <https://ffmpeg.org/releases/>.
