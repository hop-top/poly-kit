# Branch rulesets

Branch-protection policy is owned by
[hop-top/.github](https://github.com/hop-top/.github)
(`scripts/apply-rulesets.sh`, `templates/rulesets/*.json`); kit keeps
none. A new GitHub repo under an org (`scaffold.sh --forge github
--org ORG`, or `kit init --account-type=org`) gets the org rulesets
right after the initial push, via `apply-org-rulesets.sh`, which
fetches that script at a pinned commit.

- Applied: `production-branch-guardrail` and `conventional-commits`
  (default branch, `main`, `release/*`; admin role bypasses). New
  repos start on `next` only; `main` appears at the first stable
  release, when the `main` rule starts to apply.
- Required status checks are left off for now. The org guardrail
  requires `preflight / preflight` and `ci-ok / gate`, which the
  scaffold does not emit yet; a required check that never reports
  blocks every merge. Once the templates produce those jobs, drop the
  stripping in `apply-org-rulesets.sh` so the full set applies. To
  require specific checks today: `KIT_ORG_RULESETS_CHECKS=a,b`.
- Private repos are skipped with a warning and the exact command to
  run once the repo is public. A failed apply warns and never fails
  the scaffold. `--no-push` and `--forge none` skip the step.
- Pin: `ORG_RULESETS_REF` at the top of `apply-org-rulesets.sh`
  (a hop-top/.github commit SHA, release tag in the trailing comment).
  Bump: resolve the new tag with
  `gh api repos/hop-top/.github/commits/<tag> --jq .sha`, paste it,
  run `make sync-managed-assets` (`kit init` embeds a copy; a Go test
  fails on drift). Overrides: `KIT_RULESETS_REF`, `KIT_RULESETS_REPO`,
  `KIT_BRANCH_PROTECTION_CMD`.
- Existing repos: run `apply-org-rulesets.sh --dry-run ORG/REPO` to
  preview, without `--dry-run` to apply.

Tests: [test-apply-org-rulesets.sh](test-apply-org-rulesets.sh) (shimmed `gh`, no network).
