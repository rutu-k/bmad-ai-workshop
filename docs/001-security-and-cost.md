---
id: "001"
type: docs
status: draft
source: "terraform/ (eks.tf, kms.tf, iam.tf, karpenter.tf, nodegroups.tf, vpc.tf, addons.tf, .checkov.yaml); plans/001-eks-cluster.md sections 8, 10, 11; specs/001-eks-cluster.md sections 1.2-1.4; reviews/001-eks-cluster.md"
approved_by: ""
---
# Security and cost

Covers the security controls the code implements, the risks the plan accepted, the findings the review left open, and what drives the cost. Status is as of the review, `reviews/001-eks-cluster.md` (`changes-requested`). Nothing here is approved yet.

## Security controls

| Control | Implementation | Requirement | Tested in plan | Location |
|---------|----------------|-------------|----------------|----------|
| Private nodes and control plane placement | All node groups and the cluster use private subnets. Placement is not asserted in tests (M-2). | FR-06, FR-10 | No (M-2) | `eks.tf`, `nodegroups.tf` |
| Restricted public API endpoint | Public access on, limited to required `public_access_cidrs`. `0.0.0.0/0` needs an explicit opt-in. | FR-07, ADR-03 | Yes (negative test for `0.0.0.0/0`) | `eks.tf`, `variables.tf` |
| Secrets encryption with a CMK | Secrets key created by the EKS module, rotation on. | FR-08 | Yes | `eks.tf` |
| Control-plane logging | Five log types. Retention `log_retention_days` (30). Encrypted with the logs CMK. | FR-09 | Yes | `eks.tf`, `kms.tf` |
| Flow logs | ALL traffic, encrypted log group, retention 30 days | FR-23 | Yes | `vpc.tf` |
| IMDSv2 required | `http_tokens = required` on every node group. Hop limit 1 by default. | FR-14 | Yes | `nodegroups.tf` |
| Encrypted node volumes | `encrypted = true` on every root volume. AWS-managed key by default. | FR-15 | Partly (CMK branch not tested) | `nodegroups.tf`, `iam.tf` |
| IRSA trust scoped by `sub` and `aud` | `StringEquals` on `<issuer>:sub` (one service account) and `<issuer>:aud` = `sts.amazonaws.com`. No wildcards. | FR-18 | Partly (rendered values not checked, M-1) | `iam.tf` |
| Least-privilege node roles | Exactly `AmazonEKSWorkerNodePolicy` and `AmazonEC2ContainerRegistryReadOnly`. CNI via IRSA. | FR-22 | Yes | `nodegroups.tf`, `karpenter.tf` |
| No wildcard IAM | No `*` actions in our policies or in the Karpenter module. Karpenter read actions use `Resource: *` with specific actions (K-4). | NFR-04 | Static review only | `iam.tf`, `karpenter.tf` |
| Default security group locked down | Managed with no ingress or egress rules | NFR-05 | Static review only | `vpc.tf` |
| Cluster access via API | `authentication_mode = "API"`, access entries only, no `aws-auth` ConfigMap, creator gets no implicit admin | ADR-05 | Yes | `eks.tf` |
| Karpenter queue encrypted | SQS SSE-SQS | FR-28 | Partly (queue policy content not checked) | `karpenter.tf` |
| No secrets or account IDs in code | Only placeholders (`123456789012`, RFC 5737 addresses). Account ID comes from a data source. | NFR-03 | Static review only | `terraform.tfvars.example`, `kms.tf` |
| Plan-only tests | Terratest calls only `InitAndPlan*`. CI greps for `Apply` and `Destroy`. | NFR-09, NFR-11 | CI guard | `.github/workflows/terraform-ci.yml` |

Two KMS policy notes. The logs key policy grants `kms:*` on `*` to the account root, which is the standard administration statement. The service statement is limited by an encryption-context condition to log groups in this account and region.

## Checkov skips

Skips live in `.checkov.yaml` and as inline comments on the module blocks. Each has a stated reason.

| Check | Where | Reason given | Review note |
|-------|-------|--------------|-------------|
| CKV_AWS_38, CKV_AWS_39 | `eks.tf` | Public endpoint is intentional and CIDR-restricted (ADR-03, D8) | Accepted in plan |
| CKV_AWS_58 | `eks.tf` | Secrets encryption set through `create_kms_key`. Checkov cannot resolve the module's dynamic block. | Accepted |
| CKV_AWS_111, CKV_AWS_356 | `eks.tf` | Module IPv6 CNI policy is off by default (`create_cni_ipv6_iam_policy = false`) | m-10: may not apply inside the module. Confirm or drop. |
| CKV_AWS_109, CKV_AWS_111, CKV_AWS_356 | `kms.tf` | KMS key policy `Resource: "*"` refers to this key only | Accepted |
| CKV_AWS_356 | `karpenter.tf` | `ec2:Describe*` and `pricing:GetProducts` have no resource scope (K-4) | Accepted |
| CKV_AWS_338 | `.checkov.yaml` (global) | Retention is a cost and compliance variable, default 30 days (D6) | Accepted |
| CKV_TF_1 | `.checkov.yaml` (global) | Registry modules use exact versions; provider lock file covers providers | Accepted |
| CKV2_AWS_12 | `.checkov.yaml` (global) | Default SG is restricted in `vpc.tf` | m-9: global skip suppresses a real check. Scope it or remove it. |
| CKV2_AWS_5 | `.checkov.yaml` (global) | Node SG attached inside the module | m-9: same concern |

The justification for the two global CKV2 skips says the graph false positives "appear only in the Linux CI container, not on macOS". That claim is unverified. Plan-listed skips CKV_AWS_130, CKV_AWS_189 and CKV_AWS_382 are not recorded in `.checkov.yaml` (m-4). The review's checkov run reported 313 passed, 0 failed and 34 skipped.

## Accepted risks

These are the plan's risk register entries (plan section 11, approved by Ruturaj with the plan). The review did not raise new ones.

| ID | Risk | Accepted treatment | Status |
|----|------|--------------------|--------|
| R1 / K-1 | Single NAT gateway is an AZ single point of failure for all private egress. It affects image pulls, STS for IRSA and Karpenter API calls, and it adds cross-AZ data charges. | Accepted for cost (D1). Documented here. Per-AZ NAT is a later variable change. | Accepted |
| K-2 | Offline plan still hits STS through module data sources | Stub-endpoint fallback (plan section 9.6) | **Open**, see B-2 |
| K-3 | Module drift or breaking change in the EKS 20.x Karpenter submodule | Exact pins; plan T-01 checks inputs | Open |
| K-4 | Karpenter submodule policy uses `Resource: *` for read actions and may attach SSM by default | Extra policies set to `{}`; per-resource checkov skips | Accepted |
| K-5 | Spot nodes receive non-batch pods (no taint) | Label-only isolation per spec. Follow-up to add a taint. | Accepted, follow-up |
| K-6 | Add-on versions incompatible with the Kubernetes version | Plan T-01 queries `describe-addon-versions`. There is no compatibility table in the repo. | **Open**, tied to B-1 |
| K-7 | Public endpoint misconfigured | Required variable, validation, F2 guard | Mitigated in code |
| K-8 | Hop limit 1 breaks workloads that use IMDS | Documented. `imds_hop_limit` variable. | Accepted |
| K-9 | CMK for EBS selected later without grants for the node role or EBS CSI role | Conditional inline policy on EBS CSI role only. The node role is not covered. | **Open**: see the open question in [architecture](001-architecture.md#iam) |
| K-10 | Logs CMK policy mistakes fail at apply, not plan | Policy checked against the AWS documentation pattern. The first real apply is the test. | Accepted, first apply is owner's check |
| K-11 | Karpenter v1 permissions differ from the controller version the operator installs | Controller version is out of scope; compatibility note in docs | Accepted |
| m-3 | `offline_plan` is a test switch in production code | Review: acceptable, since the plan asks for it | Accepted |
| m-7 | `OVERWRITE` on add-ons can clobber manual changes | Review: acceptable for this scope; documented in the [runbook](001-runbook.md#troubleshooting) | Accepted |

## Open findings (not accepted)

The review found these. They are open, and the review says they must be resolved before merge. Nothing here is accepted by the review.

| ID | Severity | Finding | Required action |
|----|----------|---------|-----------------|
| B-1 | Blocker | Kubernetes version conflict: code defaults to `1.35`, spec and plan say `1.31`, tests expect a `1.35` floor | Decision needed. Either revert to 1.31 or record a new decision and update the spec and plan. Change one side only. |
| B-2 | Blocker | Plan-only suite reaches live STS through `data.aws_caller_identity` (NFR-09 breach) | Implement the plan 9.6 STS stub and set `offline_plan = true` in test vars |
| M-1 | Major | IRSA `sub` and `aud` values are not asserted against the rendered trust policy | Assert the `for_each` source and the trust configuration |
| M-2 | Major | Subnet placement of cluster and node groups is not asserted | Assert `subnet_ids` |
| M-3 | Major | Subnet containment in `vpc_cidr` and overlap are not validated | Add checks and negative tests |
| M-4 | Major | EBS CSI node DaemonSet has no system-taint toleration | Verify against the add-on schema and set it |
| M-5 | Major | CI uses Go 1.22; module needs 1.23 | Set CI to Go 1.23 |
| M-6 | Major | Negative and positive test coverage gaps (EBS CMK branch, unrestricted-access opt-in, NFR-04 and NFR-05 automation) | Add tests |
| m-1 to m-12 | Minor | See the review. Includes the cluster name cap (38 characters versus plan 99), file names, unguarded `split` and `tonumber`, unpinned workflow actions, global checkov skips, and the `OVERWRITE` note. | Follow-up |

## Cost

The plan's estimate is indicative. It was built from public on-demand prices in `ap-south-1` for 730 hours per month, and the plan says prices must be rechecked with the AWS pricing calculator at review time. The repo does not measure cost.

| Item | Basis | Approx. USD / month |
|------|-------|---------------------|
| EKS control plane | $0.10/h | 73 |
| NAT gateway and EIP | about $0.056/h plus $0.005/h EIP, plus $0.056/GB processed | 45 (plus data) |
| `system`: 2 x t3.medium | about $0.045/h each | 66 |
| `general`: 2 x m6i.large | about $0.10/h each | 145 |
| `spot`: 1 x m6i.large | about 65-70% below on-demand | 25 |
| EBS gp3, 50 GB x 5 nodes | about $0.09/GB-month | 22 |
| KMS (2 CMKs) plus requests | $1 per key | 3 |
| CloudWatch Logs (audit and flow logs) | ingest and storage | 5 to 40 |
| SQS and EventBridge | usage-based | under 1 |
| **Idle baseline** | | **about 385 to 420** |
| **Scaled to max with traffic** (general 4, spot 5, 500 GB NAT egress) | | **about 500 to 800** |

Cost drivers, in order of impact:

1. Node count and instance size. `general` and `system` run on-demand all the time. The `general` and `spot` maximums set the ceiling.
2. The single NAT gateway: its hourly fee, and the data processed through it. Traffic to AWS services from private subnets goes through NAT, because VPC endpoints are out of scope.
3. The EKS control plane's fixed hourly fee.
4. CloudWatch Logs. Control-plane audit logs and ALL-traffic VPC flow logs are the main variable costs. Retention is 30 days by default.
5. Detailed EC2 monitoring (`enable_monitoring = true`) on every node group. The plan treats this as a deliberate choice.

Cost is a planning estimate only. The repo applies nothing, so it incurs no cost while planning.
