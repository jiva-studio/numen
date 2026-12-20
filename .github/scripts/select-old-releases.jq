# The version folders under releases/ that the prune deletes, one name a line.
#
# Input: the Bunny Storage listing of releases/.
# Arguments: $now (seconds since the epoch), $days (how long a nightly is kept),
# $keep (how many stable releases are kept), $pinned (the folders a shelf names).
#
# A folder that is not a version, such as a shelf, is never named.
def stable: test("^v[0-9]+\\.[0-9]+\\.[0-9]+$");
def nightly: test("^v[0-9]+\\.[0-9]+\\.[0-9]+-nightly\\.[0-9]+$");
# Storage writes its times in UTC, with a fraction of a second and no zone.
def seconds: sub("\\.[0-9]+"; "") | sub("Z?$"; "Z") | fromdateiso8601;

[.[] | select(.IsDirectory) | { name: .ObjectName, created: (.DateCreated | seconds) }] as $all
| ([$all[] | select(.name | stable)]
    | sort_by(.name | ltrimstr("v") | split(".") | map(tonumber))
    | reverse
    | .[$keep:]
    | map(.name))
  + [$all[] | select((.name | nightly) and .created < $now - $days * 86400) | .name]
| .[]
| select(IN($pinned[]) | not)
