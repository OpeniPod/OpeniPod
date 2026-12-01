#!/usr/bin/env bash

set -euo pipefail

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
claim_script="$script_dir/claim-issue.sh"
test_root=$(mktemp -d "${TMPDIR:-/tmp}/openipod-claim-test.XXXXXX")
trap 'rm -rf -- "$test_root"' EXIT

fail() {
  printf 'test-claim-issue: %s\n' "$*" >&2
  exit 1
}

assert_equal() {
  local expected=$1
  local actual=$2
  local context=$3
  [[ $expected == "$actual" ]] || \
    fail "$context: expected '$expected', got '$actual'"
}

run_claim() {
  local repo=$1
  shift
  (cd -- "$repo" && "$claim_script" "$@")
}

remote_ref() {
  local ref=$1
  git ls-remote --refs "$remote_repo" "$ref" | awk -v ref="$ref" '$2 == ref { print $1 }'
}

make_commit() {
  local repo=$1
  local branch=$2
  local filename=$3
  local content=$4
  git -C "$repo" switch --quiet -c "$branch" master
  printf '%s\n' "$content" > "$repo/$filename"
  git -C "$repo" add "$filename"
  git -C "$repo" -c user.name='OpeniPod test' -c user.email='test@example.invalid' \
    commit --quiet -m "Add $filename"
}

assert_claim_history_contains() {
  local new_oid=$1
  local old_oid=$2
  git --git-dir="$remote_repo" cat-file -p "$new_oid" | \
    grep -Fqx "parent $old_oid" || fail 'lease history did not retain the old claim'
}

remote_repo="$test_root/remote.git"
seed_repo="$test_root/seed"
agent_one="$test_root/agent-one"
agent_two="$test_root/agent-two"
mkdir -p "$seed_repo"
git init --bare --quiet "$remote_repo"
git -C "$seed_repo" init --quiet -b master
git -C "$seed_repo" config user.name 'OpeniPod test'
git -C "$seed_repo" config user.email 'test@example.invalid'
printf 'base\n' > "$seed_repo/README.md"
git -C "$seed_repo" add README.md
git -C "$seed_repo" commit --quiet -m 'Initial commit'
git -C "$seed_repo" remote add origin "$remote_repo"
git -C "$seed_repo" push --quiet -u origin master
git clone --quiet "$remote_repo" "$agent_one"
git clone --quiet "$remote_repo" "$agent_two"
for repo in "$agent_one" "$agent_two"; do
  git -C "$repo" config user.name 'OpeniPod test'
  git -C "$repo" config user.email 'test@example.invalid'
done

# Exactly one session can acquire the same empty issue lease concurrently.
set +e
run_claim "$agent_one" claim 3 session-race-alpha >"$test_root/race-alpha.log" 2>&1 &
race_alpha_pid=$!
run_claim "$agent_two" claim 3 session-race-bravo >"$test_root/race-bravo.log" 2>&1 &
race_bravo_pid=$!
wait "$race_alpha_pid"
race_alpha_status=$?
wait "$race_bravo_pid"
race_bravo_status=$?
set -e
if [[ $race_alpha_status -eq 0 && $race_bravo_status -ne 0 ]]; then
  race_owner=session-race-alpha
elif [[ $race_bravo_status -eq 0 && $race_alpha_status -ne 0 ]]; then
  race_owner=session-race-bravo
else
  cat "$test_root/race-alpha.log" "$test_root/race-bravo.log" >&2
  fail 'concurrent claim did not have exactly one winner'
fi
race_lease_ref=refs/heads/ai/claims/issue-3
race_lease_oid=$(remote_ref "$race_lease_ref")
[[ -n $race_lease_oid ]] || fail 'concurrent claim did not create its lease ref'
run_claim "$agent_one" claim 3 "$race_owner" >/dev/null
race_renewed_oid=$(remote_ref "$race_lease_ref")
assert_claim_history_contains "$race_renewed_oid" "$race_lease_oid"
loser=session-race-alpha
[[ $race_owner == "$loser" ]] && loser=session-race-bravo
if run_claim "$agent_two" claim 3 "$loser" >"$test_root/active-claim.log" 2>&1; then
  fail 'a different session acquired an unexpired lease'
fi

# Publish appends a lease update and creates the issue branch atomically.
make_commit "$agent_one" work-1 notes.md 'first change'
published_oid=$(git -C "$agent_one" rev-parse HEAD)
lease_before_publish=$(remote_ref "$race_lease_ref")
run_claim "$agent_one" publish 3 "$race_owner" "$published_oid" >/dev/null
assert_equal "$published_oid" "$(remote_ref refs/heads/issue/3)" 'published branch'
lease_after_publish=$(remote_ref "$race_lease_ref")
assert_claim_history_contains "$lease_after_publish" "$lease_before_publish"

# A divergent commit must never replace a previously published branch.
make_commit "$agent_two" divergent-work other-notes.md 'divergent change'
divergent_oid=$(git -C "$agent_two" rev-parse HEAD)
if run_claim "$agent_two" publish 3 "$race_owner" "$divergent_oid" >"$test_root/divergent.log" 2>&1; then
  fail 'publish replaced the work branch with a divergent commit'
fi
assert_equal "$published_oid" "$(remote_ref refs/heads/issue/3)" 'work branch after rejected publish'

# Expiry allows a takeover, retains lease history, and rejects the former owner.
OPENIPOD_LEASE_SECONDS=2 run_claim "$agent_one" claim 4 session-old-owner >/dev/null
expired_lease=$(remote_ref refs/heads/ai/claims/issue-4)
make_commit "$agent_one" work-4 old-owner.md 'old owner change'
old_owner_commit=$(git -C "$agent_one" rev-parse HEAD)
sleep 3
OPENIPOD_LEASE_SECONDS=60 run_claim "$agent_two" claim 4 session-new-owner >/dev/null
takeover_lease=$(remote_ref refs/heads/ai/claims/issue-4)
assert_claim_history_contains "$takeover_lease" "$expired_lease"
if run_claim "$agent_one" publish 4 session-old-owner "$old_owner_commit" >"$test_root/stale-publish.log" 2>&1; then
  fail 'a former owner published after lease takeover'
fi
[[ -z $(remote_ref refs/heads/issue/4) ]] || fail 'stale publish created an issue branch'

# Taking over an expired claim leaves its already published work branch intact.
OPENIPOD_LEASE_SECONDS=2 run_claim "$agent_one" claim 5 session-published-owner >/dev/null
make_commit "$agent_one" work-5 saved.md 'saved work'
saved_work=$(git -C "$agent_one" rev-parse HEAD)
OPENIPOD_LEASE_SECONDS=2 run_claim "$agent_one" publish 5 session-published-owner "$saved_work" >/dev/null
sleep 3
OPENIPOD_LEASE_SECONDS=60 run_claim "$agent_two" claim 5 session-takeover-owner >/dev/null
assert_equal "$saved_work" "$(remote_ref refs/heads/issue/5)" 'work branch after takeover'

printf 'All claim-issue tests passed.\n'
