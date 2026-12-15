#!/usr/bin/env bash
# A throwaway Jellyfin for webfin's scenarios: five short test films (two of them part
# watched), a user "viewer", and the web driver signed in as that user (WEB_STATE says
# where its browser profile lives). Prints the env
# lines the scenarios need. Needs docker, ffmpeg, a built `sub` and the web plugin.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=${JF_ROOT:-/tmp/jf}
mkdir -p "$root"/{config,cache,media/Films}
for f in "Brief Encounter (1945)" "The Third Man (1949)" "Roman Holiday (1953)" "Local Hero (1983)" "Amélie (2001)"; do
  [ -f "$root/media/Films/$f/$f.mkv" ] && continue
  mkdir -p "$root/media/Films/$f"
  ffmpeg -loglevel error -f lavfi -i testsrc=duration=600:size=320x240:rate=5 -f lavfi -i sine=duration=600 \
    -c:v libx264 -preset ultrafast -crf 40 -c:a aac -shortest "$root/media/Films/$f/$f.mkv"
done
docker run -d --name jf --network host -v "$root/config:/config" -v "$root/cache:/cache" -v "$root/media:/media" jellyfin/jellyfin:latest >/dev/null
until curl -sf http://127.0.0.1:8096/System/Info/Public >/dev/null; do sleep 2; done
TOKEN=$("$here/jellyfin-setup.sh")
sleep 20 # first library scan
A="Authorization: MediaBrowser Client=\"webfin\", Device=\"webfin\", DeviceId=\"webfin1\", Version=\"1\", Token=\"$TOKEN\""
ids=$(curl -sf "http://127.0.0.1:8096/Items?Recursive=true&IncludeItemTypes=Movie" -H "$A" | python3 -c 'import json,sys;[print(i["Name"]+"\t"+i["Id"]) for i in json.load(sys.stdin)["Items"]]')
for pair in "Brief Encounter:2000000000" "Local Hero:4250000000"; do
  id=$(echo "$ids" | grep "^${pair%%:*}" | cut -f2)
  for ep in Playing Playing/Stopped; do
    curl -sf -X POST "http://127.0.0.1:8096/Sessions/$ep" -H "$A" -H 'Content-Type: application/json' -d "{\"ItemId\":\"$id\",\"PositionTicks\":${pair##*:}}"
  done
done
# Sign the web driver in once, as a person would (Remember Me keeps it across restarts).
web="${SUB_PLUGINS:?set SUB_PLUGINS to the folder holding the web plugin}/web"
for call in \
  '{"verb":"web.open","params":{"url":"http://127.0.0.1:8096/web/"}}' \
  '{"verb":"web.wait","params":{"role":"button","name":"Sign In"}}' \
  '{"verb":"web.fill","params":{"role":"textbox","nth":0,"within_role":"form","text":"viewer"}}' \
  '{"verb":"web.fill","params":{"role":"textbox","nth":1,"within_role":"form","text":"viewer-pass"}}' \
  '{"verb":"web.press","params":{"role":"checkbox","name":"Remember Me"}}' \
  '{"verb":"web.press","params":{"role":"button","name":"Sign In"}}' \
  '{"verb":"web.wait","params":{"role":"link","name":"Films","within_role":"banner"}}'; do
  echo "$call" | "$web" >/dev/null
done
echo "export JELLYFIN_URL=http://127.0.0.1:8096 JELLYFIN_TOKEN=$TOKEN JELLYFIN_CONTAINER=jf"
