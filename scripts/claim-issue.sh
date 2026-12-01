#!/usr/bin/env bash

set -euo pipefail

usage() {
  cat <<'USAGE'
Usage:
  scripts/claim-issue.sh claim ISSUE SESSION
  scripts/claim-issue.sh publish ISSUE SESSION [COMMIT]

Use a unique session ID. Claims last one hour by default.
OPENIPOD_LEASE_SECONDS may specify a duration from 1 to 604800 seconds.
USAGE
}

fail() {
  printf 'claim-issue: %s\n' "$*" >&2
  exit 1
}

remote_oid() {
  local ref=$1 output oid reported_ref status=0
  output=$(git ls-remote --exit-code --refs -- "$remote" "$ref") || status=$?
  case $status in
    0) ;;
    2) return 0 ;;
    *) fail "cannot read $ref" ;;
  esac
  IFS=$'\t' read -r oid reported_ref <<< "$output"
  [[ $reported_ref == "$ref" && $oid =~ ^([a-f0-9]{40}|[a-f0-9]{64})$ &&
     $output != *$'\n'* ]] || fail "invalid response for $ref"
  printf '%s\n' "$oid"
}

fetch_commit() {
  local oid=$1
  if ! git cat-file -e "$oid^{commit}" 2>/dev/null; then
    git fetch --quiet --no-tags --no-recurse-submodules --no-write-fetch-head \
      --refmap= -- "$remote" "$oid" || fail "cannot fetch commit $oid; retry"
  fi
  [[ $(git rev-parse --verify "$oid^{commit}") == "$oid" ]] ||
    fail "remote object $oid is not a commit"
}

read_lease() {
  local message tree
  local -a fields
  fetch_commit "$old_lease"
  tree=$(git show -s --format=%T "$old_lease")
  [[ $tree == "$empty_tree" ]] || fail 'lease commit does not have an empty tree'
  message=$(git show -s --format=%B "$old_lease")
  mapfile -t fields <<< "$message"
  [[ ${#fields[@]} -eq 4 && ${fields[0]} == openipod-lease-v1 &&
     ${fields[1]} == "issue=$issue" &&
     ${fields[2]} =~ ^session=([A-Za-z0-9._-]{8,128})$ ]] ||
    fail 'malformed lease; refusing to overwrite it'
  owner=${BASH_REMATCH[1]}
  [[ ${fields[3]} =~ ^expires=([1-9][0-9]{0,11})$ ]] ||
    fail 'malformed lease expiry; refusing to overwrite it'
  expiry=${BASH_REMATCH[1]}
}

make_lease() {
  local expires=$1
  local -a parent=()
  if [[ -n $old_lease ]]; then
    parent=(-p "$old_lease")
  fi
  printf 'openipod-lease-v1\nissue=%s\nsession=%s\nexpires=%s\n' \
    "$issue" "$session" "$expires" |
    git -c user.name='OpeniPod issue coordinator' \
      -c user.email='openipod-coordinator@users.noreply.github.com' \
      commit-tree "$empty_tree" "${parent[@]}"
}

if [[ ${1-} == --help || ${1-} == -h ]]; then
  usage
  exit
fi
case "${1-}:$#" in
  claim:3|publish:3|publish:4) ;;
  *) usage >&2; exit 2 ;;
esac
action=$1
issue=$2
session=$3
[[ $issue =~ ^[1-9][0-9]{0,8}$ ]] || fail 'invalid issue number'
[[ $session =~ ^[A-Za-z0-9._-]{8,128}$ ]] || fail 'invalid session ID'
ttl=${OPENIPOD_LEASE_SECONDS:-3600}
[[ $ttl =~ ^[1-9][0-9]{0,5}$ ]] && (( ttl <= 604800 )) ||
  fail 'OPENIPOD_LEASE_SECONDS must be an integer from 1 to 604800'

remote=$(git remote get-url --push --all origin) || fail 'origin is not configured'
[[ -n $remote && $remote != *$'\n'* ]] || fail 'origin needs exactly one push URL'
lease_ref="refs/heads/ai/claims/issue-$issue"
work_ref="refs/heads/issue/$issue"
old_lease=$(remote_oid "$lease_ref")
empty_tree=$(git mktree </dev/null)
owner=
expiry=0
if [[ -n $old_lease ]]; then
  read_lease
fi
now=$(date +%s)
if (( expiry > now )) && [[ $owner != "$session" ]]; then
  fail "Issue #$issue is held by another session until epoch $expiry"
fi

if [[ $action == claim ]]; then
  new_lease=$(make_lease "$((now + ttl))")
  git push --quiet --no-follow-tags "--force-with-lease=$lease_ref:$old_lease" \
    -- "$remote" "$new_lease:$lease_ref" ||
    fail 'claim could not be published; check the current remote claim before retrying'
  printf 'Claimed Issue #%s until epoch %s.\n' "$issue" "$((now + ttl))"
  exit
fi

(( expiry > now )) || fail "Issue #$issue has no active claim"
commit=$(git rev-parse --verify --end-of-options "${4:-HEAD}^{commit}") ||
  fail 'the requested commit does not exist'
old_work=$(remote_oid "$work_ref")
if [[ -n $old_work ]]; then
  fetch_commit "$old_work"
  git merge-base --is-ancestor "$old_work" "$commit" ||
    fail "commit does not extend the published branch $work_ref"
fi
now=$(date +%s)
(( expiry > now )) || fail "claim for Issue #$issue expired during publication"
new_lease=$(make_lease "$((now + ttl))")
git push --quiet --atomic --no-follow-tags \
  "--force-with-lease=$lease_ref:$old_lease" \
  "--force-with-lease=$work_ref:$old_work" \
  -- "$remote" "$new_lease:$lease_ref" "$commit:$work_ref" ||
  fail 'atomic publication failed; check both remote refs before retrying'
printf 'Published Issue #%s at %s.\n' "$issue" "$commit"
