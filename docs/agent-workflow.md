# Shared GitHub workflow

Use this workflow for GitHub issues authorized by a maintainer.
Start with a small change that can be accepted through automated checks
and independent review. The same instructions apply to a terminal agent
and an agent in VS Code.

## One-time setup

Clone OpeniPod and install Git, Bash and GitHub CLI. In a terminal at
the repository root, sign in with your own GitHub account and check access.

```sh
gh auth login --hostname github.com --web
gh api user --jq .login
gh repo view OpeniPod/OpeniPod --json viewerPermission
```

Contributors need write access. Git uses the authentication configured for
the remote, for example your SSH key with an SSH remote. Open the root of
the checkout in VS Code. On Windows, you can run these shell commands in a
VS Code workspace opened in WSL.

If `gh` returns HTTP 401 after you signed in, try the saved login without
inheriting environment tokens for this command.

```sh
env -u GH_TOKEN -u GITHUB_TOKEN gh api user --jq .login
```

If this returns the expected login, remove the outdated token from the
shell or launcher environment before starting the agent. Account and
repository checks do not require displaying a token.

Start work by asking your agent to take a GitHub issue. The agent follows
the root [AGENTS.md](../AGENTS.md) and reads the relevant repository skill
files directly if its client does not discover them. Keep credentials
outside the repository.

## Product decisions

Check whether the work needs a decision about direction, supported platforms,
feature scope or priority, or a significant change to the user experience.
If the decision is open, give the human the options and their trade-offs.
Begin work that depends on the decision only after the human makes an explicit
choice. Record it in the issue or PR. This applies even when the change passes
automated checks and qualifies for immediate merge.

## Start and publish

1. Read the issue, linked dependencies, open PRs, and relevant
   [product](product.md) and [architecture](architecture.md) docs.
   Confirm that `origin` is the OpeniPod repository. Fetch the latest
   default branch, start from it in an isolated checkout, and use its
   reservation helper before making any changes.
2. Check for an active PR or existing work for the issue, including its
   linked PRs and reported plans. Continue existing work only when the
   current owner has handed it off or the reservation has expired. Use a
   fresh random session ID for each independent session, and keep it for
   the duration of the work.
3. Reserve the issue before editing with
   `bash scripts/claim-issue.sh claim ISSUE SESSION`. The branch
   `claims/issue-ISSUE` stores a temporary reservation. Rerun the same
   command with the same session ID before it expires if work is still in
   progress. When taking over an expired reservation, inspect any published
   commits on `issue/ISSUE` and preserve them.
4. Publish one short plan in the existing Draft PR or in one Issue comment
   until a Draft PR exists. Record the base commit, relevant areas,
   contracts, dependencies and planned checks. Update that plan if the
   design or dependencies change. For work across a contract boundary,
   publish the expected behavior and integration tests early so dependents
   can implement against it. Shared file paths alone are not blockers.
5. Publish the implementation using
   `bash scripts/claim-issue.sh publish ISSUE SESSION [COMMIT]`. It checks
   the reservation and updates both refs atomically. Before publishing
   changes to a PR already configured for Auto-merge, disable Auto-merge.
   Use an existing PR for that branch if present. Otherwise create a
   Draft PR targeting the default branch. Reference the Issue and use `Closes #N` once the PR
   actually delivers the issue. If interrupted after publishing the branch
   but before opening the PR, discover the existing branch on resume.

If a Git command fails, reread the remote refs and PR before retrying,
because the remote may have accepted the update. If the reservation was
lost, stop publishing. When two sessions race, the session whose remote
ref update wins owns the reservation. Expiry permits takeover but does not
grant permission to rewrite published feature history. The helper is
intended for contributors running this workflow and does not change
repository access control.

## Review and integrate

- Run focused checks and `make all`. Recheck dependency merges, current
  base, and overlapping contracts before requesting review. Update the
  branch and repeat affected checks if its base is stale.
- Mark the draft ready for review once it is ready to be checked. Run an
  independent code and contract review using a different eligible GitHub
  identity and a separate agent session. The reviewer records the
  reviewed head and base, findings and checks. Before approving, confirm
  the reviewed head is current and the base remains compatible.
- Confirm that any important product decisions have an explicit human
  decision recorded. Assess separately whether the implementation needs human
  acceptance. For a change that needs
  listening, UI feedback or a physical device, provide the build, the
  tested SHA, steps and expected results. Keep that PR out of Auto-merge
  until that version receives positive human acceptance. Enforcement of
  this decision is a workflow rule until an independent required
  integration check exists.
- After independent review and any required
  acceptance, use GitHub's regular merge path.
  `gh pr merge PR --auto --rebase --match-head-commit SHA` enables
  Auto-merge while required checks are pending. With all requirements
  already satisfied, the same command can merge immediately. GitHub must
  enforce `Go checks`, current base and required approvals. If the head
  changes, require review of the new head before enabling Auto-merge
  again. Do not use administrative bypasses.
- Confirm the merge on GitHub and let the closing reference update the
  issue. Review approval cannot come from the implementer's own account.

For the first run, verify the flow with two contributors and one small
documentation issue. Check that the second session detects the reservation,
that independent approval and CI control integration, and that no one has
to merge the PR manually.
