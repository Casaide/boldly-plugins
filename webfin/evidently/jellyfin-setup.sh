#!/usr/bin/env bash
# Completes a fresh Jellyfin's startup wizard, adds /media/Films, prints an access token.
set -euo pipefail
J=${J:-http://127.0.0.1:8096}
H='Authorization: MediaBrowser Client="webfin", Device="webfin", DeviceId="webfin1", Version="1"'
# The wizard's endpoints answer a little after the server does.
for _ in $(seq 60); do curl -sf -X POST "$J/Startup/Configuration" -H 'Content-Type: application/json' -d '{"UICulture":"en-US","MetadataCountryCode":"GB","PreferredMetadataLanguage":"en"}' && break; sleep 2; done
curl -sf -X POST "$J/Startup/Configuration" -H 'Content-Type: application/json' -d '{"UICulture":"en-US","MetadataCountryCode":"GB","PreferredMetadataLanguage":"en"}'
curl -sf "$J/Startup/User" >/dev/null
curl -sf -X POST "$J/Startup/User" -H 'Content-Type: application/json' -d '{"Name":"viewer","Password":"viewer-pass"}'
curl -sf -X POST "$J/Startup/RemoteAccess" -H 'Content-Type: application/json' -d '{"EnableRemoteAccess":true,"EnableAutomaticPortMapping":false}'
curl -sf -X POST "$J/Startup/Complete"
TOKEN=$(curl -sf -X POST "$J/Users/AuthenticateByName" -H "$H" -H 'Content-Type: application/json' -d '{"Username":"viewer","Pw":"viewer-pass"}' | python3 -c 'import json,sys;print(json.load(sys.stdin)["AccessToken"])')
A="Authorization: MediaBrowser Client=\"spike\", Device=\"spike\", DeviceId=\"spike1\", Version=\"1\", Token=\"$TOKEN\""
curl -sf -X POST "$J/Library/VirtualFolders?name=Films&collectionType=movies&refreshLibrary=true" -H "$A" -H 'Content-Type: application/json' -d '{"LibraryOptions":{"PathInfos":[{"Path":"/media/Films"}],"EnableInternetProviders":false}}'
echo "$TOKEN"
