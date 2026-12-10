<!-- bmad:context -->
<!-- Verified 2026-12-10 against 56c15a3. Managed by bmad-project-context; edits inside this block are replaced on refresh. Keep anything you want preserved outside the markers. -->

## Policy

- Artifact stages write only to their own folder: `intents/`, `stories/`, `specs/`, `plans/`, `tests/`, `reviews/`, `docs/`, `terraform/`. Write only to the folder owned by the current stage.
- Never create an artifact for a stage unless its upstream artifact exists on `feature-bmad`; stop and report the missing upstream instead.
- Open PRs against `feature-bmad` only, from branch `stage/<ID>-<stage>`.

## Conventions that differ from defaults

- Artifact files are named `<NNN>-<slug>.md` and carry front-matter: `id`, `type`, `status`, `source`, `approved_by`.

## Tests (`tests/`)

- Go Terratest, plan-only: call `InitAndPlan*` only; never `Apply*` or `Destroy*`.
- Use fake credentials; never touch real AWS.

## Terraform (`terraform/`)

- Pin provider and module versions.
- Never hardcode secrets or account IDs.
- Plan-only; never apply.
- Before finishing, run `terraform fmt`, `terraform validate`, `tflint` and `checkov`; fix failures.

<!-- /bmad:context -->
