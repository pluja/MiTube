# MiTube

A lightweight, self-hosted video library for family memories. It looks and feels like YouTube,
runs as one small container, and keeps everything in plain folders you can back up and keep forever.

## Run it

```sh
docker build -t mitube .          # or: podman build -t mitube .
docker run -d --name mitube -p 8080:8080 \
  -v /path/to/library:/library \
  -v /path/to/mitube-data:/data \
  mitube
docker logs mitube                # first run: shows the one-time setup link
```

On first start the log prints a **setup link** (`/setup/…`). Open it to create the admin account.
Until then, nobody can sign in, so no one else on your network can claim the admin account first.

On a phone or tablet, use the browser's "Install app" / "Add to Home Screen" option to install it as
an app. Installing (and secure cookies) need HTTPS when you're not on `localhost`: put it behind Caddy,
Tailscale Serve, or your NAS's reverse proxy, and set `MITUBE_TRUST_PROXY=1` so MiTube sees the
real client address and protocol. Only set that behind a proxy.

With Podman rootless, add `--userns=keep-id` so the container can write to the mounted folders.

## The library format (the important part)

The **folder is the source of truth**. MiTube keeps no database. It rebuilds its index from disk at
startup (or when you click *Rescan library*).

```
library/
  2026/
    2026-08-02_crete-beach-day/
      video.mp4      the original, never modified
      meta.json      title, description, date, tags, people (created for you if missing)
      thumb.jpg      poster image (generated if missing; replace it with your own anytime)
```

- One folder per video. The folder name must be unique; `YYYY-MM-DD_some-title` is recommended, and
  the date and title are taken from it when `meta.json` is created.
- How you group folders (by year, by event…) is up to you; MiTube searches the whole tree.
- Folders starting with `.` are ignored.
- `meta.json` is plain, human-editable JSON:

```json
{
  "title": "Crete — first day at the beach",
  "description": "Sand everywhere, a jellyfish scare…",
  "date": "2026-08-02",
  "tags": ["holiday", "summer"],
  "people": ["Maya", "Leo"],
  "video": "video.mp4"
}
```

`duration`, `width`, `height` and `added` are filled in automatically.

Comments, likes and view counts are saved next to the video as `comments.json`, so they become part
of the archive. Each entry stores the person's name as well as their ID, so the file still makes
sense without MiTube.

### The data folder

`data/` holds things that belong to the *installation*, not the memories:

```
data/
  auth.json            accounts, sessions, invites, guest links (mode 0600, secrets hashed)
  progress/<user>.json "continue watching" positions
```

**Backup** means copying the library folder (and `data/` if you want to keep accounts): `rsync -a library/ /mnt/backup/library/`, restic, Borg,
or a USB drive. Everything stays readable without MiTube: standard video files, JPEGs and JSON.

## Family & guests

- **Family accounts:** an admin creates an invite link (*Family & sharing → Invite*). It works once
  and expires after 7 days. The person picks a name and a password. If someone forgets their
  password, the admin creates a reset link the same way.
- **Admins** can invite people, share guest links, rescan the library and delete any comment.
  **Family** members can watch, comment, reply, like and edit their own comments.
- **Guest links** share one video with someone who has no account (*Share → Create guest link*):
  - The token is 256 random bits. Only a SHA-256 hash is stored, so a leaked `auth.json` reveals no
    working links.
  - Every link must expire (1 day to 1 year). Admins can switch a link off at any time, and that
    takes effect immediately, even mid-video. Guest sessions also expire after 24 hours.
  - An optional PIN (4–8 digits, stored as a PBKDF2 hash) locks for 15 minutes after 5 wrong tries.
    Guessing is also rate-limited per IP address.
  - A guest sees only that video's title, date and description. No people, tags, comments, file
    paths, other videos or library API.
  - Downloading is off by default (the button is hidden). A determined guest can still save a video
    they're allowed to stream, so only share what you're comfortable with.
  - `Referrer-Policy: no-referrer` and a strict CSP are sent on every page, so links can't leak to
    other sites.
- Passwords use PBKDF2-SHA256 (600,000 iterations) from Go's standard library. Sign-in is
  rate-limited, and state-changing requests from other sites are rejected.

## Develop

Requirements: Go ≥ 1.24, Node ≥ 20, ffmpeg.

```sh
make sample   # generate a fake library of test clips in ./dev-library
make dev      # Go API on :8080 + Vite hot reload on http://localhost:5173
make run      # production build, served on :8080
make test     # Go tests, including the guest-link security tests
```

```
main.go                     entry point (serve | scan)
internal/library/           folder scanning, meta.json, ffprobe/ffmpeg, search
internal/auth/              accounts, sessions, invites, guest links, rate limiting
internal/social/            comments.json (comments, likes, views) per video folder
internal/progress/          per-person "continue watching"
internal/server/            JSON API, range-request video streaming, embedded UI
web/src/ui/                 the component library (tokens.css + one .svelte file per component)
web/src/parts/              feature pieces built from ui/ (comments, guest-link dialog)
web/src/pages/              pages, built only from ui/ and parts/
web/src/lib/                router, player, API client, small state modules
web/public/                 PWA manifest, icons, service worker
```

The design system is documented live at **/styleguide**.

### API

All `/api` and `/media` routes need a family session, except sign-in and guest routes. Media also
accepts a guest session, but only for that guest's one video.

| Method | Path | |
|---|---|---|
| GET | `/api/auth/me` · POST `/api/auth/login` · `/logout` · `/setup` · `/join` | accounts |
| POST | `/api/guest/open` | open a guest link (with PIN) |
| GET | `/api/videos?q=&tag=&year=&person=&offset=&limit=` | list / search |
| GET | `/api/videos/{id}` | one video + likes/views + related |
| GET/POST/PATCH/DELETE | `/api/videos/{id}/comments[/{cid}]` | comments |
| PUT | `/api/videos/{id}/like` · POST `/api/videos/{id}/view` | likes, views |
| GET | `/api/continue` · GET `/api/progress` · PUT `/api/progress/{id}` | continue watching |
| GET | `/api/facets` | years, tags, people with counts |
| — | `/api/admin/users`, `/invites`, `/guest-links` | admin |
| POST | `/api/rescan` | re-read the library from disk (admin) |
| GET | `/media/{id}/video` · `/media/{id}/thumb` | original file (supports seeking), thumbnail |
