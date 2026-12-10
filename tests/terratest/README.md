# Terratest: plan-only tests for `terraform/`

Plan-only Go Terratest suite for the EKS root module in `../../terraform`. It asserts on the planned values of the
configuration. It never applies or destroys anything and never touches real AWS.

## Guarantees

- Only `terraform.InitAndPlanAndShowWithStructE` and `terraform.InitAndPlanE` are used. There is no `Apply*` or
  `Destroy*` call. CI greps for those names and fails the build if they appear.
- `terraform/` is copied to a temp directory with `test_structure.CopyTerraformFolderToTemp`. `testdata/providers_override.tf`
  is dropped into that copy. The repo's `terraform/` is never modified.
- Init runs with `-backend=false`.
- Environment is fake: `AWS_ACCESS_KEY_ID=fake`, `AWS_SECRET_ACCESS_KEY=fake`, `AWS_EC2_METADATA_DISABLED=true`.
- Inputs in `testdata/plan.tfvars` are fake or documentation values only (RFC 5737 CIDR, `123456789012` account placeholders).

## Prerequisites

- Go (module `go` directive is 1.23 because Terratest v0.49.0 pulls `golang.org/x/crypto` v0.36, which requires Go 1.23).
- Terraform on `PATH`. CI uses 1.9.8.
- Network access for `terraform init` to download the pinned providers and modules.
- No AWS credentials. The tests set the fake credentials themselves.

## How to run

```sh
cd tests/terratest
go test -v -timeout 20m ./...
```

Run only the negative tests, or only one positive test:

```sh
go test -v -run TestNegative ./...
go test -v -run TestManagedNodeGroups ./...
```

## Test to requirement map

Requirement IDs refer to `specs/001-eks-cluster.md`. The Kubernetes floor of 1.35 is from the task brief and differs
from the spec's 1.31 default (see known issues).

| Test | File | Requirement IDs |
|------|------|-----------------|
| `TestVPCSubnetsNATAndELBTags` | `eks_plan_test.go` | FR-01, FR-02, FR-03, FR-04, FR-16 |
| `TestEKSControlPlaneEndpointSecretsAndLogging` | `eks_plan_test.go` | FR-06, FR-07, FR-08, FR-09 |
| `TestManagedNodeGroups` | `eks_plan_test.go` | FR-10, FR-11, FR-12, FR-13, FR-14, FR-15, FR-16, FR-22 |
| `TestOIDCIRSAAndManagedAddons` | `eks_plan_test.go` | FR-17, FR-18, FR-19, FR-20, FR-21 (tolerations only, see gaps) |
| `TestKarpenterNodeRoleQueueAndEventRules` | `eks_plan_test.go` | FR-27, FR-28 |
| `TestFlowLogsAndRequiredTags` | `eks_plan_test.go` | FR-23; default tags have no requirement ID (Plan 001 section 2) |
| `TestOutputsAreNonSensitiveAndComplete` | `eks_plan_test.go` | FR-24 |
| `TestNegativeInvalidInputsFailPlan/vpc CIDR prefix outside /16-/24` | `negative_test.go` | FR-02, NFR-06 |
| `TestNegativeInvalidInputsFailPlan/private subnet CIDR is not a valid CIDR` | `negative_test.go` | FR-02, NFR-06 |
| `TestNegativeInvalidInputsFailPlan/even number of AZs` | `negative_test.go` | FR-02, NFR-06 |
| `TestNegativeInvalidInputsFailPlan/kubernetes version 1.31 is below the 1.35 floor` | `negative_test.go` | FR-06 |
| `TestNegativeInvalidInputsFailPlan/kubernetes version 1.34 is below the 1.35 floor` | `negative_test.go` | FR-06 |
| `TestNegativeInvalidInputsFailPlan/public endpoint open to 0.0.0.0/0 without opt-in` | `negative_test.go` | FR-07 |
| `TestNegativeInvalidInputsFailPlan/log retention not accepted by CloudWatch` | `negative_test.go` | FR-09 |

## Not covered by plan tests

These need a human, a static check, or a different tool:

- FR-05 (backend documented, never initialised), FR-25 (`terraform.tfvars.example` placeholders), FR-26 (docs): static review.
- FR-29 and AC-06 (sandbox `terraform plan`): human-run with operator credentials, never in this suite (NFR-12).
- NFR-01 to NFR-05, NFR-07, NFR-08, NFR-10: `fmt`, `validate`, `tflint`, `checkov` and static review.
- FR-21 ordering (coredns and EBS CSI after node groups): no plan-visible signal in the JSON plan.
- FR-18 `sub` condition values: the cluster OIDC issuer is unknown at plan time. The suite asserts the `irsa_subjects`
  output and that the trust policy uses `StringEquals`, `sts.amazonaws.com` and `sts:AssumeRoleWithWebIdentity`.
  The rendered `sub` and `aud` values are not checked.

## Known issues (tests fail on purpose)

These tests report defects in the implementation. They are not to be fixed by weakening assertions.

1. **Plan needs live STS (testability defect).** `terraform plan` fails with `InvalidClientTokenId` on
   `data.aws_caller_identity` in `kms.tf`, plus the same data source inside the `vpc`, `eks`, `eks.kms`, three
   `eks_managed_node_group` instances and `karpenter` modules. `skip_requesting_account_id` does not stop the data
   source calling STS. Every positive test fails at `basePlan` with this error. Suggested fix: make the account ID an input
   variable (for example `account_id`) for the root module. The module-internal reads cannot be changed without
   forking the modules, so that part needs a decision.
2. **Kubernetes floor not enforced (FR-06).** `kubernetes_version` validation only checks the `1.NN` format. Versions
   below 1.35 (for example `1.31`, `1.34`) are accepted. Both negative cases fail until a `>= 1.35` rule is added.
3. **Spec and plan say 1.31.** `specs/001-eks-cluster.md` (A2, FR-06, FR-19) and `plans/001-eks-cluster.md` default to
   1.31. The code defaults to 1.35. The spec and plan need updating, or the floor needs an explicit decision.
4. **No add-on compatibility table.** `plans/001-eks-cluster.md` refers to a version table verified in T-01, but no such
   table exists. The suite pins the add-on defaults from `terraform/variables.tf` (`addon_versions`).
5. **Go version.** CI runs Go 1.22 (`.github/workflows/terraform-ci.yml`). This module needs Go 1.23 through
   Terratest v0.49.0. Go 1.22 will try to auto-download the 1.23 toolchain, or CI should use Go 1.23.
