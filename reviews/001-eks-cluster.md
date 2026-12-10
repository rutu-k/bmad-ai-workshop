---
id: "001"
type: review
status: changes-requested
source: "branch feature-bmad (vs main): terraform/, tests/terratest/"
reviewed_against:
  - specs/001-eks-cluster.md
  - plans/001-eks-cluster.md (approved by Ruturaj)
approved_by: ""
---
# Review 001: EKS cluster Terraform and plan-only Terratest

Scope: `terraform/` (21 files plus lock file) and `tests/terratest/` (7 Go and fixture files), as committed on `feature-bmad` (HEAD `eb97790`). Diff vs `main`: 2,152 lines. No code was edited.

## Checks run (read-only)

| Check | Result |
|-------|--------|
| `terraform fmt -check -recursive` | Pass |
| `terraform validate` | Pass (local Terraform 1.17.3; CI pins 1.9.8, so re-run under 1.9.8) |
| `tflint` (repo `.tflint.hcl`) | Pass |
| `checkov -d terraform` (repo `.checkov.yaml`) | Pass: 313 passed, 0 failed, 34 skipped. One warning: `Unable to load module (terraform-aws-modules/kms/aws)` |
| `go test` (Terratest) | Not run. It would call the live STS endpoint (see B-2). The test README already documents that it fails. |
| Sandbox `terraform plan` (FR-29, AC-06) | Not run. Human-only per D5 / NFR-12. |

## 1) Requirement-by-requirement conformance

Status: ✅ met · ⚠️ partial or weakly evidenced · ❌ not met · ⏳ pending a later stage

| Req | Statement (short) | Evidence | Status |
|-----|-------------------|----------|--------|
| FR-01 | VPC via pinned `terraform-aws-modules/vpc` | [vpc.tf:1-3](terraform/vpc.tf) `5.21.0` | ✅ |
| FR-02 | 3 public + 3 private subnets, 3 AZs from region | [vpc.tf:7,9-10](terraform/vpc.tf); [variables.tf:12-25](terraform/variables.tf) | ⚠️ AZ/count OK. Subnets are not checked to lie in `vpc_cidr` or to not overlap (M-3) |
| FR-03 | Exactly one NAT gateway | [vpc.tf:12-14](terraform/vpc.tf); test asserts count 1 ([eks_plan_test.go:60](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-04 | Public / private / cluster ELB tags | [vpc.tf:23-31](terraform/vpc.tf); asserted ([eks_plan_test.go:49-52](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-05 | S3 backend commented, never initialised | [backend.tf:1-10](terraform/backend.tf) | ✅ |
| FR-06 | EKS via pinned module, private subnets, K8s default **1.31** | Module pinned [eks.tf:7-8](terraform/eks.tf), private subnets [eks.tf:13-15](terraform/eks.tf). Default is **1.35** [variables.tf:40](terraform/variables.tf) | ❌ B-1 |
| FR-07 | Private + public endpoint, CIDRs required, no `0.0.0.0/0` default | [eks.tf:17-19](terraform/eks.tf); [variables.tf:113-132](terraform/variables.tf); negative test ([negative_test.go:49-54](tests/terratest/negative_test.go)) | ✅ |
| FR-08 | CMK with rotation for secrets | [eks.tf:21-27](terraform/eks.tf); asserted ([eks_plan_test.go:81-82](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-09 | 5 log types, retention 30, KMS-encrypted | [eks.tf:29-32](terraform/eks.tf); asserted ([eks_plan_test.go:79-86](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-10 | Exactly 3 MNGs (`system`, `general`, `spot`) in private subnets | [nodegroups.tf:30-64](terraform/nodegroups.tf); subnet placement not asserted (M-2) | ⚠️ |
| FR-11 | `system`: on-demand, small, 2/2/2, taint `CriticalAddonsOnly=true:NoSchedule` | [nodegroups.tf:31-45](terraform/nodegroups.tf); asserted ([eks_plan_test.go:100-108](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-12 | `general`: on-demand, min < max | [nodegroups.tf:47-54](terraform/nodegroups.tf); [variables.tf:265-268](terraform/variables.tf) | ✅ |
| FR-13 | `spot`: SPOT, ≥2 types, `workload=batch` | [nodegroups.tf:56-63](terraform/nodegroups.tf); [variables.tf:227-230](terraform/variables.tf) | ✅ |
| FR-14 | IMDSv2 required, hop limit documented | [nodegroups.tf:10-14](terraform/nodegroups.tf); [variables.tf:189-198](terraform/variables.tf); asserted | ✅ |
| FR-15 | EBS encrypted, AWS-managed default, CMK selectable | [nodegroups.tf:16-27](terraform/nodegroups.tf); CMK branch [iam.tf:49-65](terraform/iam.tf) untested | ⚠️ |
| FR-16 | `karpenter.sh/discovery` on private subnets and node SG | [vpc.tf:28](terraform/vpc.tf); [eks.tf:52](terraform/eks.tf); asserted ([eks_plan_test.go:53,145](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-17 | OIDC provider planned | [eks.tf:34](terraform/eks.tf); asserted ([eks_plan_test.go:152](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-18 | IRSA roles, trust scoped by `sub` and `aud` | Trust [iam.tf:1-27](terraform/iam.tf) is correct in code. Tests never check the rendered `sub` value (M-1). Karpenter trust is module-rendered and uses `StringEquals` (module `main.tf:178`) | ⚠️ |
| FR-19 | Add-ons pinned via variables, compatible with 1.31 | Pinned to the 1.35 line [variables.tf:299-302](terraform/variables.tf); not 1.31 (B-1). No compatibility table (plan K-6, T-01) | ❌ B-1 |
| FR-20 | vpc-cni and ebs-csi reference IRSA ARNs | [addons.tf:12,33](terraform/addons.tf); asserted ([eks_plan_test.go:183-186](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-21 | coredns and EBS CSI tolerate system taint; ordered after nodes | coredns [addons.tf:28](terraform/addons.tf); EBS CSI controller only [addons.tf:36](terraform/addons.tf). EBS CSI node tolerations not set (M-4). Ordering not asserted (documented in README) | ⚠️ |
| FR-22 | Node role = worker + ECR RO only | [nodegroups.tf:7-8](terraform/nodegroups.tf); asserted ([eks_plan_test.go:140](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-23 | Flow logs to KMS log group with retention | [vpc.tf:33-39](terraform/vpc.tf); [kms.tf:41-46](terraform/kms.tf); asserted | ✅ |
| FR-24 | Outputs complete, none sensitive | [outputs.tf](terraform/outputs.tf); asserted ([eks_plan_test.go:249-264](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-25 | `terraform.tfvars.example` placeholders only | [terraform.tfvars.example](terraform/terraform.tfvars.example) (`123456789012`, RFC 5737 CIDR) | ✅ |
| FR-26 | Docs: checks, backend, no-apply | [terraform/README.md](terraform/README.md) is a stub; docs stage | ⏳ |
| FR-27 | Karpenter node role, instance profile, access entry | [karpenter.tf:14-19](terraform/karpenter.tf); asserted ([eks_plan_test.go:196-206](tests/terratest/eks_plan_test.go)) | ✅ |
| FR-28 | SQS interruption queue (SSE), EventBridge rules, queue policy | [karpenter.tf:21-23](terraform/karpenter.tf) via module; test checks rule count and existence, not policy content ([eks_plan_test.go:208-217](tests/terratest/eks_plan_test.go)) | ⚠️ |
| FR-29 | Sandbox `terraform plan` succeeds | Not run (human-only) | ⏳ |
| NFR-01 | `required_version >= 1.9`, AWS provider pinned | [versions.tf:2,7](terraform/versions.tf) (`= 5.100.0`, plan F1) | ✅ |
| NFR-02 | Exact module and provider pins; lock committed | Module `version = "20.37.2"` etc.; [.terraform.lock.hcl](terraform/.terraform.lock.hcl) committed | ✅ |
| NFR-03 | No secrets or account IDs in code | Only RFC/documentation placeholders in tests and example. `aws_caller_identity` used instead of an input (B-2) | ✅ |
| NFR-04 | No `*` actions on `*` resources | No wildcard actions in own IAM or in the Karpenter module (checked). KMS key policy has `kms:*` on `*` as the standard root statement ([kms.tf:5-14](terraform/kms.tf)). Karpenter read actions use `Resource: *` with specific actions (plan K-4) | ✅ with note |
| NFR-05 | Minimal SGs; no `0.0.0.0/0` ingress except cluster API | Default SG locked ([vpc.tf:19-21](terraform/vpc.tf)). Module SG rules not asserted in tests | ⚠️ |
| NFR-06 | Typed, described, validated variables | Present throughout. Some validations are unguarded (m-5). `cluster_name` cap differs from plan (m-1) | ⚠️ |
| NFR-07 | Single-NAT trade-off documented | Not yet (docs stage) | ⏳ |
| NFR-08 | fmt, validate, tflint, checkov pass, no HIGH | Local runs pass (see table above) | ✅ (re-run on TF 1.9.8 in CI) |
| NFR-09 | Plan-only Terratest, fake creds, no real AWS | Guard present ([terraform-ci.yml](.github/workflows/terraform-ci.yml)). Suite cannot plan offline and reaches STS (B-2) | ❌ B-2 |
| NFR-10 | Every checkov skip justified | Inline skips justified. Global skips CKV2_AWS_12/5 weakly justified (m-9). Plan-listed skips not recorded (m-4) | ⚠️ |
| NFR-11 | Nothing applies | No apply anywhere; guard enforces it in tests | ✅ |
| NFR-12 | Sandbox creds never in repo or tests | No credentials; fake creds only | ✅ |
| AC-01 | fmt, validate, tflint, checkov pass | Pass locally | ✅ |
| AC-02 | Plan-only Terratest passes with listed assertions | Every positive test fails at `basePlan`; 2 negative cases fail (B-1, B-2) | ❌ |
| AC-03 | Static pins, lock, no secrets, no 0.0.0.0/0 default, no wildcard IAM | Met by inspection | ✅ |
| AC-04 | tfvars placeholders; outputs non-sensitive; docs | Docs stub | ⚠️ |
| AC-05 | Skips justified | See NFR-10 | ⚠️ |
| AC-06 | Human sandbox plan | Not run | ⏳ |

## 2) Test quality and coverage gaps

The suite is well structured: shared memoised plan, plan-only API calls, no `Apply*` or `Destroy*`, and a CI grep guard. The problems are in what it can run and what it asserts.

- It cannot run. Every positive test fails at `basePlan` because `data.aws_caller_identity` makes a live STS call. The README records this, and the suite is red by design (see B-2).
- Trust policy values are not checked. [eks_plan_test.go:163-166](tests/terratest/eks_plan_test.go) only checks that the strings `sts.amazonaws.com` and `StringEquals` appear somewhere in the trust configuration. The `irsa_subjects` output at [eks_plan_test.go:168-170](tests/terratest/eks_plan_test.go) comes from `locals`, not from the trust policy. A swap of `vpc_cni` and `ebs_csi` subjects in `iam.tf` would not be caught (M-1).
- Negative messages are too generic. Both version cases only match `"kubernetes_version"` ([negative_test.go:41,47](tests/terratest/negative_test.go)), which matches any error that mentions the name.
- Negative coverage is 7 cases. Not covered: `allow_unrestricted_public_access` positive path, empty `public_access_cidrs`, spot with 1 type, `general` min == max, `imds_hop_limit = 3`, `node_disk_size_gb` bounds, invalid `cluster_admin_principal_arns` and `node_ebs_kms_key_arn`, and `azs` with a wrong region prefix (M-6).
- Positive coverage gaps: CMK branch for EBS (FR-15), node group and control-plane subnet placement (FR-06, FR-10), `cluster_admin` access entries, FR-28 queue policy content (EventBridge only), and NFR-04/NFR-05 are not automated (only described as static review).
- Plan §9.5 says tests set `offline_plan = true`. [plan.tfvars](tests/terratest/testdata/plan.tfvars) does not, and the override file sets the skip flags directly instead.
- Go: `atLeast` shadows the Go 1.21+ `min` builtin ([helpers_test.go:178](tests/terratest/helpers_test.go)). Typo "a add-on" ([eks_plan_test.go:266](tests/terratest/eks_plan_test.go)).

## 3) Security

- IAM least privilege: good. No wildcard actions in own code or in the Karpenter module. Node roles get exactly two managed policies (node-group and Karpenter). IRSA trust uses `StringEquals` on `sub` and `aud` ([iam.tf:15-25](terraform/iam.tf)).
- Public endpoint: restricted. CIDRs are required, `0.0.0.0/0` needs an explicit opt-in ([variables.tf:122-125](terraform/variables.tf)), and the skip is justified ([eks.tf:2-3](terraform/eks.tf)).
- KMS: secrets CMK with rotation ([eks.tf:21-27](terraform/eks.tf)). Logs CMK with rotation and a service-principal policy constrained by encryption context ([kms.tf:16-37](terraform/kms.tf)). The `kms:*` root statement is the standard default.
- Security groups: the default SG is locked down ([vpc.tf:19-21](terraform/vpc.tf)). Module SG rules are not asserted by tests (NFR-05 untested).
- IMDSv2: `http_tokens = required` with hop limit 1 ([nodegroups.tf:10-14](terraform/nodegroups.tf)). Good.
- Logging: 5 control-plane log types, 30-day retention, KMS-encrypted. Flow logs ALL traffic, KMS-encrypted, 30 days.
- Secrets and account IDs: none. Test and example data use documentation placeholders.
- Supply chain: Terraform and provider pinned exactly; modules exact (`version = "20.37.2"`); lock file committed with hashes; Terratest and Go deps pinned in `go.mod`/`go.sum`. Workflow actions are pinned to major tags, not SHAs, and `bridgecrewio/checkov-action@v12` has no checkov version pin (m-6).
- Real-AWS contact: tests use fake credentials but still send requests to the real STS endpoint (B-2). This conflicts with NFR-09 "never touch real AWS" and with plan §9.6.

## 4) Cost, reliability, maintainability

- AZ spread: nodes and pods span 3 private subnets across 3 AZs. The single NAT gateway is a known AZ-level SPOF (R1, K-1), accepted and documented in the plan.
- Add-ons: `vpc-cni` and `kube-proxy` before compute; `coredns` and `aws-ebs-csi-driver` after compute; `OVERWRITE` conflict resolution on all four ([addons.tf:8-38](terraform/addons.tf)). `OVERWRITE` can clobber manual changes (m-7).
- EBS CSI node DaemonSet: the toleration is set only on the controller ([addons.tf:36](terraform/addons.tf)). The node DaemonSet is not given tolerations for the `CriticalAddonsOnly` taint. Unless the add-on tolerates all taints by default, EBS volumes will not mount for pods on system nodes (M-4, verify against the add-on schema).
- PDB: none for coredns or other system workloads. The spec does not require one (m-8).
- Cost: idle baseline about $385–420/month per plan §10. Detailed EC2 monitoring (`enable_monitoring = true`) and flow logs with ALL traffic in CloudWatch are the main discretionary costs. Both are in plan decisions, so this is a note, not a defect.
- Maintainability: the flat root module with themed files follows ADR-04. Module pins are consistent. The `offline_plan` switch is a test hook in production code, which plan §9.5 requires (m-3). File names differ from the plan (m-2).

## Findings (sorted by severity)

### Blocker

**B-1. Kubernetes version conflicts with the approved spec and plan.** The approved plan and spec both default to 1.31. The code defaults to 1.35, and the add-on pins are the 1.35 line. The tests enforce a 1.35 floor and call the spec's 1.31 "a deviation" in a README note.
- Spec: [specs/001-eks-cluster.md:16](specs/001-eks-cluster.md) (A2), [:71](specs/001-eks-cluster.md) (FR-06), [:88](specs/001-eks-cluster.md) (FR-19).
- Plan: [plans/001-eks-cluster.md:93](plans/001-eks-cluster.md) (§3), [:184](plans/001-eks-cluster.md) (§7), K-6 at [:271](plans/001-eks-cluster.md).
- Code: [terraform/variables.tf:38-40](terraform/variables.tf) (description and default `1.35`), [:291](terraform/variables.tf) and [:299-302](terraform/variables.tf) (add-ons pinned to 1.35 line).
- Tests: [tests/terratest/helpers_test.go:21](tests/terratest/helpers_test.go) (`minK8sVersion = "1.35"`), [negative_test.go:38-48](tests/terratest/negative_test.go) (expects 1.31 and 1.34 to fail).
- The tests' 1.35 floor is in the test README, which cites "the task brief". That brief is not in the repo, so the decision has no written record.
- Fix: a decision is needed, and this review cannot make it. Either (a) revert the code to 1.31 with add-on pins for 1.31, floor `>= 1.31`, and fix the negative tests; or (b) record a new decision in the spec and plan (new approved revision), then update FR-06, FR-19, A2, K-6 and the 1.35 add-on compatibility table (T-01). Do not change only one side.

**B-2. The plan-only suite cannot plan offline and reaches the real STS endpoint.** `data.aws_caller_identity` is used in [locals.tf:3](terraform/locals.tf) and [kms.tf:12,36](terraform/kms.tf). The module also uses it, so the STS call happens at plan time. Every positive test fails at [helpers_test.go:75-83](tests/terratest/helpers_test.go). The README documents this ([README.md:75-80](tests/terratest/README.md)).
- Fake credentials don't stop the call: the override ([providers_override.tf:2-3](tests/terratest/testdata/providers_override.tf)) only changes the keys, so requests still go to the real STS endpoint. That breaks NFR-09 and plan §9.6 ("no real AWS contact in either path").
- The plan already has the answer. §9.4 says `aws_caller_identity` is unavoidable and §9.6 gives the fallback: a local stub on `127.0.0.1` for STS `GetCallerIdentity`, with `AWS_ENDPOINT_URL_STS` set to it. No change to `terraform/` is needed. The T-02 spike that decides between these was not recorded.
- Also, §9.5 expects tests to set `offline_plan = true`. [plan.tfvars](tests/terratest/testdata/plan.tfvars) does not set it.
- Fix: implement the §9.6 stub in the test harness (`helpers_test.go` `planOptions`, plus a `TestMain` or per-test stub), set `offline_plan = true` in the test vars, and confirm the plan runs with no outbound connection. Keep `InitAndPlan*` only.

### Major

**M-1. IRSA `sub` and `aud` are not asserted against the trust policy.** Tests check `irsa_subjects` output, not the rendered trust policy ([eks_plan_test.go:163-170](tests/terratest/eks_plan_test.go)). The `Contains` checks would pass if the strings appeared anywhere. Plan §9 asks for the `configuration` expressions to contain the exact service account strings.
- Fix: from `configJSON(...)` for `data.aws_iam_policy_document.irsa_trust`, assert that the `for_each` source maps `vpc_cni` to `kube-system:aws-node` and `ebs_csi` to `kube-system:ebs-csi-controller-sa`, and that `aud` is `sts.amazonaws.com`. Also assert the Karpenter controller module's trust (module `main.tf` ~line 55-62) has the same shape.

**M-2. Placement is not asserted.** FR-06 requires the cluster in private subnets, and FR-10 requires node groups in private subnets. [eks.tf:13-15](terraform/eks.tf) sets this, but no test checks `vpc_config.subnet_ids` or node group `subnet_ids` ([eks_plan_test.go:64-146](tests/terratest/eks_plan_test.go)).
- Fix: assert `subnet_ids` equals the private subnet IDs for the cluster and each node group.

**M-3. Subnet validation is weaker than the plan.** Plan §2 ([plan:73](plans/001-eks-cluster.md)) requires each subnet to fall inside `vpc_cidr`, plus a non-overlap rule. [variables.tf:88](terraform/variables.tf) and [:101](terraform/variables.tf) say so in the descriptions, but the validation at [:92-97](terraform/variables.tf) and [:105-110](terraform/variables.tf) only checks prefix length. A subnet outside the VPC would pass plan and fail at apply.
- Fix: add containment and non-overlap checks, and a negative test for each.

**M-4. EBS CSI node tolerations are not set.** [addons.tf:31-37](terraform/addons.tf) sets tolerations only for the controller. Unless the add-on's node DaemonSet tolerates all taints by default, EBS volumes will fail to mount for pods on system nodes. Verify against the `aws-ebs-csi-driver` `configuration_values` schema for `node.tolerations` or `node.tolerateAllTaints`, then set the matching value.

**M-5. CI Go version does not match the module.** [terraform-ci.yml](.github/workflows/terraform-ci.yml) uses `go-version: '1.22'`. [tests/terratest/go.mod:3](tests/terratest/go.mod) says `go 1.23.0`. The README notes Go 1.22 may auto-download the 1.23 toolchain. That is not reproducible and depends on network access in CI.
- Fix: set CI to `1.23` and remove the README caveat.

**M-6. Test coverage gaps (see section 2).** The positive and negative gaps listed there are real. Priority: the EBS CMK branch (FR-15), `allow_unrestricted_public_access` opt-in, and automated NFR-04 / NFR-05 checks, which can be a plan-JSON assertion that no statement has `Action: "*"` and that no SG ingress exceeds the public CIDR list.

### Minor

- **m-1.** `cluster_name` cap of 38 characters ([variables.tf:32](terraform/variables.tf)) differs from plan `{0,99}` ([plan:183](plans/001-eks-cluster.md)). Record the reason in the plan or the spec.
- **m-2.** File names differ from plan §1/§12: `nodegroups.tf` vs `node_groups.tf`, `iam.tf` vs `iam_irsa.tf`. Rename the files, or update the plan.
- **m-3.** `offline_plan` is a test switch in production code ([variables.tf:311-315](terraform/variables.tf), [providers.tf:4-7](terraform/providers.tf)). Plan §9.5 asks for it, so this is acceptable, but once B-2 is fixed the flags are only needed by the override.
- **m-4.** Plan-listed checkov skips (CKV_AWS_130, CKV_AWS_189, CKV_AWS_382; plan §8) are not recorded in [.checkov.yaml](terraform/.checkov.yaml). The checkov run passes, so either they don't fire (record that, per T-12) or they should be listed.
- **m-5.** Validations use `split`/`tonumber` without guards ([variables.tf:82](terraform/variables.tf), [:94](terraform/variables.tf), [:107](terraform/variables.tf)). Malformed input gives an index error instead of the validation message.
- **m-6.** Workflow actions are pinned to major tags, not SHAs (`actions/checkout@v4`, `hashicorp/setup-terraform@v3`, `terraform-linters/setup-tflint@v4`, `bridgecrewio/checkov-action@v12`). Checkov has no version pin. Pin to SHAs and set `checkov` version.
- **m-7.** `conflict resolution = OVERWRITE` on all four add-ons ([addons.tf:13-14](terraform/addons.tf) and others) can overwrite manual changes. Acceptable for this scope; note in docs.
- **m-8.** No PodDisruptionBudget for coredns or other system workloads. Not required by the spec; consider as a follow-up.
- **m-9.** Global checkov skips CKV2_AWS_12 and CKV2_AWS_5 ([.checkov.yaml:10-13](terraform/.checkov.yaml)) suppress real checks. The justification ("appear only in the Linux CI container") is unverified, and the checkov run here emitted `Unable to load module (terraform-aws-modules/kms/aws)`. Remove the global skips and confirm in CI, or scope them to the resources.
- **m-10.** Module-block skips in [eks.tf:5-6](terraform/eks.tf) (CKV_AWS_111, CKV_AWS_356) may not apply to resources inside the module. Confirm they are effective, or drop them.
- **m-11.** Test code: `atLeast` shadows the `min` builtin ([helpers_test.go:178](tests/terratest/helpers_test.go)); typo "a add-on" ([eks_plan_test.go:266](tests/terratest/eks_plan_test.go)); the shared plan is bound to the first test's `t` ([helpers_test.go:75-83](tests/terratest/helpers_test.go)).
- **m-12.** Negative test assertions match generic text (see section 2).

## Recommended fix order

1. Decide B-1 and update the spec and plan (or revert the code). Then update code, add-on pins, and the tests together.
2. Implement the B-2 STS stub and `offline_plan = true` in test vars. Confirm `go test` runs with no outbound connection, then confirm it passes.
3. Fix M-1 through M-3 (test assertions for trust, placement; validation for containment and overlap). Then M-6 (coverage gaps).
4. Verify M-4 against the add-on schema and fix.
5. M-5 (Go 1.23 in CI), then re-run fmt, validate, tflint, checkov under Terraform 1.9.8.
6. Address minor items as follow-ups.

## Verdict

**CHANGES REQUESTED.**

Blockers: B-1 (version conflict with approved spec and plan, needs a decision) and B-2 (suite cannot plan offline and reaches live STS, which violates NFR-09). Static checks (fmt, validate, tflint, checkov) pass, and the IAM, endpoint, KMS and IMDS controls are sound. Do not merge until B-1 and B-2 are resolved and the suite passes.
