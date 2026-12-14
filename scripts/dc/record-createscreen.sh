#!/usr/bin/env bash
#
# Record issue create reading the create screen on the Data Center rig, once
# approved and once refused.
#
# A script rather than manifest rows because one of the three is a refusal:
# record.sh --all counts a row that exits non-zero as failed, and this one is
# meant to exit 2. All three are dry runs, so nothing is created and a re-run
# records the same conversation.
#
#   createscreen-recorded           a Task with nothing off its screen: the
#                                   screen is read and the dry run approves.
#   createscreen-refused-recorded   the same with Story Points, which the seed
#                                   leaves off the Task create screen: refused
#                                   FIELD_NOT_ON_SCREEN before anything is sent.
#   createscreen-bug-recorded       a Bug, approved: the screen the recorded
#                                   creates of a Bug (create-twice) read first.
#
# --refresh, because the create screen is cached for a day: without it a
# profile that had already read ENG's Task screen would record a conversation
# with no screen in it, and the replay, which has no cache, would ask for one.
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
create=(issue create --project ENG --type Task --summary 'Recorded write path'
	--dry-run --refresh)

say "recording -> $dir/createscreen-recorded.datacenter.json"
JIRA_RECORD="$repo/$dir/createscreen-recorded.datacenter.json" \
	"$jr" "${create[@]}" >/dev/null

say "recording -> $dir/createscreen-bug-recorded.datacenter.json"
JIRA_RECORD="$repo/$dir/createscreen-bug-recorded.datacenter.json" \
	"$jr" issue create --project ENG --type Bug --summary 'a summary' \
	--dry-run --refresh >/dev/null

say "recording -> $dir/createscreen-refused-recorded.datacenter.json"
set +e
refusal=$(JIRA_RECORD="$repo/$dir/createscreen-refused-recorded.datacenter.json" \
	"$jr" "${create[@]}" --field 'Story Points=5' --format xml 2>&1 >/dev/null)
code=$?
set -e
case $refusal in
*'<code>FIELD_NOT_ON_SCREEN</code>'*) ;;
*)
	say "  wanted FIELD_NOT_ON_SCREEN and exit 2, got exit $code:"
	say "$refusal"
	exit 1
	;;
esac
[ "$code" -eq 2 ] || {
	say "  refused as wanted, but exit $code rather than 2"
	exit 1
}
say "recorded all three; the refusal was refused as it should be"
