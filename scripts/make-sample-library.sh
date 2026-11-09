#!/bin/sh
# Builds a small fake library (test-pattern clips) for development.
# Usage: scripts/make-sample-library.sh [dir]   (default: ./dev-library)
set -eu
root=${1:-./dev-library}

clip() { # folder, seconds, ffmpeg-source, meta-json-or-empty
  dir="$root/$(echo "$1" | cut -c1-4)/$1"
  [ -f "$dir/video.mp4" ] && return
  mkdir -p "$dir"
  ffmpeg -v error -y -f lavfi -i "$3" -f lavfi -i "sine=frequency=330:duration=$2" \
    -t "$2" -c:v libx264 -preset veryfast -pix_fmt yuv420p -c:a aac -shortest \
    -movflags +faststart "$dir/video.mp4"
  [ -n "$4" ] && printf '%s\n' "$4" > "$dir/meta.json"
  echo "made $dir"
}

clip 2026-08-02_crete-beach-day 24 "testsrc2=size=1280x720:rate=30" \
'{"title":"Crete — first day at the beach","description":"Sand everywhere, a jellyfish scare, and Leo refusing to leave the water.\nFilmed at Elafonisi.","date":"2026-08-02","tags":["holiday","summer","greece"],"people":["Maya","Leo"],"video":"video.mp4"}'
clip 2026-03-14_maya-first-bike-ride 18 "smptehdbars=size=1280x720:rate=30" \
'{"title":"Maya rides without training wheels!","description":"Three falls, one scraped knee, then off she went.","date":"2026-03-14","tags":["milestones","daily"],"people":["Maya"],"video":"video.mp4"}'
clip 2025-12-24_christmas-eve 30 "mandelbrot=size=1280x720:rate=25" \
'{"title":"Christmas Eve at Grandma'"'"'s","description":"Carols, way too many cookies, and the annual paper-hat photo.","date":"2025-12-24","tags":["christmas","family"],"people":["Maya","Leo","Grandma"],"video":"video.mp4"}'
clip 2025-06-21_summer-solstice-picnic 15 "life=size=1280x720:rate=15:mold=10:ratio=0.5:death_color=#2a4d14:life_color=#c3e88d" ""
clip 2025-02-09_snow-day 20 "cellauto=size=1280x720:rule=110:rate=25" \
'{"title":"Snow day","description":"School closed. Built a lopsided snowman named Gerald.","date":"2025-02-09","tags":["winter","daily"],"people":["Leo"],"video":"video.mp4"}'
clip 2024-09-01_leo-first-day-of-school 12 "rgbtestsrc=size=1280x720:rate=30" \
'{"title":"Leo'"'"'s first day of school","description":"Big backpack, small human.","date":"2024-09-01","tags":["milestones","school"],"people":["Leo"],"video":"video.mp4"}'
clip 2024-07-20_lake-weekend 22 "testsrc=size=1280x720:rate=30" ""
clip 2023-05-05_maya-turns-five 16 "smptebars=size=1280x720:rate=30" \
'{"title":"Maya turns five 🎂","date":"2023-05-05","tags":["birthday","milestones"],"people":["Maya"],"video":"video.mp4"}'
echo "sample library ready in $root"
