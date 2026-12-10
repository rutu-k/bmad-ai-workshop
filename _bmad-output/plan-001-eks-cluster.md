---
title: 'Terraform implementation of the production-style EKS cluster (spec 001)'
type: feature
ticket: ''
created: '2026-12-10'
status: ready-for-dev
baseline_revision: '0c9f5ac'
route: 'full'
route_source: 'pinned'
risk: 'high'
review: ''
review_source: ''
lenses_ran: []
review_loop_iteration: 0
context:
  - plans/001-eks-cluster.md
  - specs/001-eks-cluster.md
  - AGENTS.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** `terraform/` is empty. Spec 001 needs a plan-only Terraform root for a production-style EKS cluster (VPC, EKS, three node groups, IRSA, managed add-ons, Karpenter prerequisites, flow logs, KMS).

**Approach:** Implement `plans/001-eks-cluster.md` in a flat root module using pinned `terraform-aws-modules/vpc` 5.21.0 and `terraform-aws-modules/eks` 20.37.2 (plus its `karpenter` submodule), with raw resources for the logs CMK and the two small IRSA roles. Nothing is applied.

**Layout (user decision):** the 14 files the user listed, plus `karpenter.tf` (Karpenter prerequisites), `.tflint.hcl` and `.checkov.yaml` (required by plan sections 1 and 8).

**Owner decisions (this session):** proceed although the plan is `draft`; the build plan lives in `_bmad-output/`.

**Success signal:** `terraform fmt -check -recursive`, `terraform init -backend=false`, `terraform validate`, `tflint` and `checkov -d terraform` all run clean with no HIGH findings, and `terraform plan` offline with fake credentials gets past provider configuration.

**Traces:** FR-01..FR-29, NFR-01..NFR-12, AC-01, AC-03..AC-05 (AC-02 is the tests stage; AC-06 is human-run).

**Problem scope note:** `var.kubernetes_version` default `1.35` (owner change from the spec's 1.31). Add-on defaults are the 1.35 latest versions: vpc-cni `v1.23.2-eksbuild.12`, kube-proxy `v1.35.3-eksbuild.69`, coredns `v1.14.7-eksbuild.35` (AWS docs tables); ebs-csi `v1.69.0-eksbuild.1` (version given by the user as the latest for 1.35; not yet confirmed against AWS docs). Confirm with `describe-addon-versions` before apply.

**Always:**
- Exact pins: terraform `>= 1.9`, aws provider `= 5.100.0`, vpc `5.21.0`, eks `20.37.2`. Lock file committed.
- No secrets, account IDs or ARNs hardcoded; ARNs from data sources or module outputs.
- `providers.tf` holds the only `provider "aws"`; `backend.tf` is comments only.
- No `0.0.0.0/0` default; no wildcard IAM actions on `*` except documented Karpenter read-only actions (checkov skip with justification).
- Every variable has `type` and `description`; bounded ones have `validation`.
- `default_tags` plus tags on every resource that takes tags.
- Never run `apply`, `destroy`, or any AWS-touching command.

**Never:**
- Per-AZ NAT, VPC endpoints, cluster-autoscaler, Karpenter controller install, `aws-auth`, kubernetes/helm providers.
- Writes outside `terraform/` except `_bmad-output/plan-001-eks-cluster.md`.
- Tests, docs runbook (owned by later stages).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|---------------|---------------------------|----------------|
| FR-07 | Open public CIDR | `public_access_cidrs = ["0.0.0.0/0"]`, no opt-in | validation fails | plan refused |
| FR-07 | Opt-in open CIDR | same plus `allow_unrestricted_public_access = true` | accepted | none |
| FR-02 | Wrong AZ count | `private_subnet_cidrs` length 2 | validation fails | plan refused |
| FR-13 | Single spot type | `spot_instance_types = ["m6i.large"]` | validation fails | plan refused |
| FR-09 | Bad retention | `log_retention_days = 45` | validation fails | plan refused |
| FR-14 | Bad hop limit | `imds_hop_limit = 3` | validation fails | plan refused |

## Code Map

- `plans/001-eks-cluster.md` sections 1-13: source of truth for layout, pins, IAM matrix and checkov skips.
- `specs/001-eks-cluster.md` section 2: requirement text.
- `terraform/` is empty except `.gitkeep`; nothing to reuse.

## Tasks & Acceptance

**Execution:**
- [ ] `terraform/versions.tf` -- pins terraform and providers -- NFR-01, NFR-02
- [ ] `terraform/providers.tf` -- only aws provider, `default_tags`, offline switches -- NFR-09
- [ ] `terraform/backend.tf` -- commented S3 example only -- FR-05
- [ ] `terraform/variables.tf` -- all typed, described, validated inputs -- NFR-06
- [ ] `terraform/locals.tf` -- names, tags, AZs, node group map inputs -- FR-02, FR-16
- [ ] `terraform/vpc.tf` -- vpc module, single NAT, flow logs, default SG lockdown -- FR-01..04, FR-23
- [ ] `terraform/kms.tf` -- logs CMK with rotation and logs service policy -- FR-09, FR-23
- [ ] `terraform/eks.tf` -- eks module: cluster, endpoint, secrets CMK, logging, access entries -- FR-06..09, FR-17
- [ ] `terraform/nodegroups.tf` -- three managed groups, launch template, taints, labels -- FR-10..16, FR-22
- [ ] `terraform/iam.tf` -- raw IRSA roles for vpc-cni and ebs-csi (+ conditional CMK policy) -- FR-18, FR-20
- [ ] `terraform/addons.tf` -- cluster_addons locals (versions, IRSA ARNs, tolerations) consumed by eks.tf -- FR-19..21
- [ ] `terraform/karpenter.tf` -- eks//modules/karpenter: controller IRSA, node role, access entry, SQS, EventBridge -- FR-18, FR-27, FR-28
- [ ] `terraform/outputs.tf` -- non-sensitive outputs incl. irsa_subjects -- FR-24
- [ ] `terraform/terraform.tfvars.example` -- placeholders only -- FR-25, FR-29
- [ ] `terraform/README.md` -- stub pointing to docs stage -- FR-26 (deferred)
- [ ] `terraform/.tflint.hcl` and `terraform/.checkov.yaml` -- aws ruleset; justified skips -- NFR-08, NFR-10
- [ ] `terraform init -backend=false` -- generates `.terraform.lock.hcl` -- NFR-02

**Acceptance Criteria:**
- AC-01: WHEN fmt, init, validate, tflint and checkov run on `terraform/`, the system shall report no errors and no HIGH findings.
- AC-02: WHEN a skip is added to checkov, the system shall list it with a justification in `.checkov.yaml`.
- AC-03: WHEN `terraform/` is searched, the system shall contain no account IDs, secrets, or `0.0.0.0/0` defaults.
- AC-04: WHEN plan runs offline with fake credentials and `offline_plan = true`, the system shall get past provider setup.

## Implementation Notes

## Verification

**Commands:**
- `terraform -chdir=terraform fmt -check -recursive` -- expected: exit 0
- `terraform -chdir=terraform init -backend=false` -- expected: exit 0, lock file written
- `terraform -chdir=terraform validate` -- expected: Success
- `tflint --chdir terraform` -- expected: no issues
- `checkov -d terraform --framework terraform --compact` -- expected: no HIGH failures

**Manual checks:**
- Human `aws eks describe-addon-versions --kubernetes-version 1.31` confirms add-on versions (K-6).
- Human sandbox `terraform plan -var-file=terraform.tfvars.example` (FR-29), not run by agents.

</frozen-after-approval>
