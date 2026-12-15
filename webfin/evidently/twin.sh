#!/bin/sh
# WEBFIN-05: the twin test, offline (sub test against a twin of the web driver).
[ -n "$SUB" ] && [ -n "$SUB_PLUGINS" ] || { echo "SUB and SUB_PLUGINS are not set"; exit 77; }
cd "$(dirname "$0")/.." && exec "$SUB" test -plugins "$SUB_PLUGINS" webfin.test.cue testdata/show-resume.cue resume.cue films.cue
