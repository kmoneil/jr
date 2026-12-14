#!/usr/bin/env bash
#
# Record three chained `issue changes` polls against the Data Center rig.
#
# A sequence and not a set of manifest rows, for the reason record-writes.sh
# gives: each poll's --since is the token the poll before it printed, and the
# second poll exists to report two edits made in one second between them,
# which is issue 321's boundary. So the order is fixed:
#
#   1. an edit to ENG-1, then poll 1 over the last ten minutes;
#   2. edits to ENG-2 and ENG-4 started together at the top of a second, then
#      poll 2 from poll 1's token, which must report both once;
#   3. poll 3 from poll 2's token, with nothing new: empty, complete, and a
#      token of its own.
#
# The edits add a label stamped with the time, so a re-run always changes
# something, and a re-run is a re-record with new times.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)

# shellcheck disable=SC1091
. "$here/common.sh"

require_rig >/dev/null || exit 2
[ -z "${CONTEXT_PATH:-}" ] || {
	say "refusing: this instance is served under ${CONTEXT_PATH}, and these"
	say "cassettes are the root ones. Clear CONTEXT_PATH and re-create it."
	exit 2
}

dir=internal/resource/issue/testdata
query='project = ENG'

# poll <n> <since> records one poll and prints the token it issued.
poll() {
	local out=$dir/changes-poll$1-recorded.datacenter.json doc
	say "recording -> $out"
	doc=$(JIRA_RECORD="$repo/$out" "$jr" issue changes --since "$2" --jql "$query" \
		--format xml) || {
		say "  poll $1 failed; the cassette may be partial"
		return 1
	}
	printf '%s\n' "$doc" | sed -n 's:.*<next-since-token>\([^<]*\)</next-since-token>.*:\1:p'
}

pause() { python3 -I -c "import time; time.sleep($1)"; }
top_of_second() { python3 -I -c 'import time; time.sleep(1.02 - time.time() % 1)'; }

stamp=$(date -u +%H%M%S)
"$jr" issue edit ENG-1 --add-label "poll1-$stamp" >/dev/null
# Past the second the edit was written in, so poll 1's window holds it.
pause 2.5
first=$(poll 1 -10m)

top_of_second
"$jr" issue edit ENG-2 --add-label "pair-$stamp" >/dev/null &
"$jr" issue edit ENG-4 --add-label "pair-$stamp" >/dev/null &
wait
pause 2.5
second=$(poll 2 "$first")

poll 3 "$second" >/dev/null
say "recorded three polls; poll 2 should report ENG-2 and ENG-4 once each"
