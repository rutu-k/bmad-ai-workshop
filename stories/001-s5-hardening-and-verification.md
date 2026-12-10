---
id: "001-s5"
type: story
status: draft
source: intents/001-eks-cluster.md
approved_by: ""
---
# Story 001-s5: Security hardening, example inputs and end-to-end verification

## User value
As a platform engineer, I want a final hardening pass, example inputs and a passing end-to-end plan, so that the whole configuration can be reviewed and trusted as production-style without ever running `apply`.

## Acceptance criteria
1. Root module exposes useful outputs (cluster name, endpoint, OIDC issuer, node group names) and contains no sensitive values.
2. Security review confirms across all stories: IMDSv2 required, EBS encrypted, KMS key rotation, minimal security groups, least-privilege IAM; any `checkov` skips are listed with a written justification.
3. VPC flow logs are planned to an encrypted log group with retention (or the omission is documented as an explicit decision).
4. A `terraform.tfvars.example` with only placeholder values lets `terraform plan` succeed in the sandbox account.
5. All variables have types, descriptions and validation where bounded (e.g. K8s version, AZ count of 3).
6. Provider and module versions are pinned exactly and the lock file is committed.
7. The full-stack gates pass: `terraform fmt -check`, `terraform validate`, `tflint`, `checkov` (no HIGH findings), and the plan-only Terratest suite (`InitAndPlan*` only, fake credentials, no `Apply*`/`Destroy*`).
8. Documentation covers how to run the checks, the backend setup (documented not applied) and the explicit "no apply" policy.

## Dependencies
- 001-s1, 001-s2, 001-s3, 001-s4 (all must be complete).

## Out of scope
- `terraform apply`, workload deployment, CI/CD for apps.
- New infrastructure capabilities beyond the approved intent.
- Ongoing observability stack (Prometheus, Grafana, alerting).
