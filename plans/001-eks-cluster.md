---
id: "001"
type: plan
status: ready-for-dev
source: specs/001-eks-cluster.md
approved_by: "Ruturaj"
---
# Plan 001: Terraform architecture and implementation plan for the EKS cluster

Author: Winston (architect). Input: `specs/001-eks-cluster.md` (draft, decisions D1-D9 resolved). This plan writes nothing outside `plans/`; all paths under `terraform/` and `tests/` below are the layout the later stages will create.

Principles: boring technology, community modules where they carry real weight, raw resources where the module would hide something we must assert, everything plan-testable offline.

## 0. Findings against the spec (resolve before build)

| # | Finding | Plan treatment |
|---|---------|----------------|
| F1 | NFR-01 says provider `~> 5.x`, NFR-02 says exact pins. | Pin exact (`= 5.100.0` candidate) in `versions.tf`, plus the committed lock file. Exact value confirmed in T-01. |
| F2 | FR-07 "rejecting `0.0.0.0/0` unless explicitly provided" is ambiguous. | Validation rejects `0.0.0.0/0` unless a second bool `allow_unrestricted_public_access = true` is also set (default `false`). |
| F3 | NFR-03 says ARNs use data sources; AC-02 requires offline plans with fake credentials. Any `aws_caller_identity` makes STS calls. | Own code uses only `aws_partition` (offline) and one `aws_caller_identity`; the EKS module needs one regardless. Offline strategy in section 9. A spike (T-02) proves it before more is built. |
| F4 | FR-18 requires `sub`/`aud` assertions, but IRSA trust policies contain the cluster OIDC issuer, which is unknown at plan time. | Test asserts the `configuration` expressions and a plan-known output (section 9). |
| F5 | FR-26 (docs) and FR-05 backend docs belong to the `docs/` stage; this plan only fixes the backend file shape. | `backend.tf` ships commented; docs stage writes the runbook. |
| F6 | Stories s3/s4 still use autoscaler wording. | Per spec; the owning stage updates them. Not touched here. |
| F7 | `spot` has no taint in the spec; batch isolation is label-only. | Follow spec (label only). Recorded as risk K-5. |

## 1. Terraform layout

Flat root module, no local child modules (ADR-04). Community modules are consumed with exact versions.

```
terraform/
  versions.tf              required_version, required_providers (exact pins)
  providers.tf             provider "aws" only; offline switches; default_tags
  backend.tf               commented S3 backend example; nothing else
  variables.tf             all inputs, typed, validated
  locals.tf                derived names, tags, node group map, add-on config
  vpc.tf                   module "vpc" (+ flow logs via module)
  kms.tf                   logs CMK (EKS log group + flow log group)
  eks.tf                   module "eks": cluster, endpoint, secrets KMS, logging, OIDC, access entries, add-ons
  node_groups.tf           locals + module input for system/general/spot (kept separate for readability; consumed by eks.tf)
  iam_irsa.tf              raw IRSA roles: vpc-cni, ebs-csi (+ optional CMK policy)
  karpenter.tf             module "karpenter" (eks//modules/karpenter): controller IRSA, node role + profile, SQS, EventBridge
  outputs.tf
  terraform.tfvars.example placeholders only
  .terraform.lock.hcl      committed
  .tflint.hcl              aws ruleset, pinned
  .checkov.yaml            skip list with justification comments
tests/                     (tests stage) Go Terratest, plan-only
docs/                      (docs stage) runbook, backend, no-apply policy
```

Module pins (candidates, exact values verified in T-01; must be at least 7 days old and mutually compatible):

| Component | Pin (candidate) |
|-----------|-----------------|
| terraform | `>= 1.9` (FR NFR-01) |
| aws provider | `5.100.0` |
| `terraform-aws-modules/vpc/aws` | `5.21.0` |
| `terraform-aws-modules/eks/aws` (and `//modules/karpenter`) | `20.37.2` (same version for both) |

## 2. Network design (FR-01..05, FR-16, NFR-07)

All values are variables; defaults shown. No `aws_availability_zones` lookup: `azs` is a required-length-3 list variable; the default is derived from `region` as a plain string (`["${var.region}a","${var.region}b","${var.region}c"]` in `locals.tf`) when `var.azs` is `null`.

| Item | Default | Variable |
|------|---------|----------|
| Region | `ap-south-1` | `region` |
| AZs | `ap-south-1a/b/c` | `azs` (null = derive; validated length 3, distinct) |
| VPC CIDR | `10.0.0.0/16` | `vpc_cidr` |
| Private subnets (nodes and pods) | `10.0.0.0/20`, `10.0.16.0/20`, `10.0.32.0/20` (4091 usable each; VPC CNI is IP hungry) | `private_subnet_cidrs` (length 3) |
| Public subnets (NAT, ELBs) | `10.0.100.0/24`, `10.0.101.0/24`, `10.0.102.0/24` | `public_subnet_cidrs` (length 3) |

Validation: all CIDRs parse with `cidrnetmask`, private/public lists have length 3, each subnet falls inside `vpc_cidr` (`cidrsubnet`-free check via `can(cidrhost(...))` plus a documented non-overlap rule).

NAT strategy (D1, FR-03): `enable_nat_gateway = true`, `single_nat_gateway = true`, `one_nat_gateway_per_az = false`. All private route tables point at the one NAT in public subnet 0. Trade-off (R1): loss of that AZ breaks egress for every AZ (image pulls, STS for IRSA, Karpenter API calls); data path crosses AZs (billed). Documented in docs stage (NFR-07).

DNS: `enable_dns_hostnames = true`, `enable_dns_support = true`. Default SG locked down via `manage_default_security_group = true` with no rules (CKV2_AWS_12).

Tagging:
- Provider `default_tags`: `Project`, `Environment`, `ManagedBy=terraform`, `Spec=001`, plus `var.tags`.
- Public subnets: `kubernetes.io/role/elb=1`, `kubernetes.io/cluster/<name>=shared`.
- Private subnets: `kubernetes.io/role/internal-elb=1`, `kubernetes.io/cluster/<name>=shared`, `karpenter.sh/discovery=<name>`.
- Node security group (via EKS module `node_security_group_tags`): `karpenter.sh/discovery=<name>`.

Flow logs (D3, FR-23): VPC module `enable_flow_log`, `flow_log_destination_type = "cloud-watch-logs"`, `create_flow_log_cloudwatch_log_group = true`, `create_flow_log_cloudwatch_iam_role = true`, `flow_log_cloudwatch_log_group_kms_key_id = aws_kms_key.logs.arn`, retention `var.log_retention_days`, `traffic_type = "ALL"`.

## 3. EKS configuration (FR-06..09, FR-17, FR-19..21)

`module "eks"` (ADR-01), inputs:

| Concern | Setting |
|---------|---------|
| Version | `cluster_version = var.kubernetes_version` (default `1.31`, validated `^1\.[0-9]{2}$`) |
| Placement | `vpc_id`, `subnet_ids = private`, `control_plane_subnet_ids = private` |
| Endpoint (ADR-03, D8) | `cluster_endpoint_private_access = true`, `cluster_endpoint_public_access = true`, `cluster_endpoint_public_access_cidrs = var.public_access_cidrs` |
| Secrets encryption | `create_kms_key = true`, `enable_kms_key_rotation = true`, `cluster_encryption_config = { resources = ["secrets"] }`, `kms_key_enable_default_policy = true`, key admins from `var.kms_key_administrators` |
| Logging | `cluster_enabled_log_types = ["api","audit","authenticator","controllerManager","scheduler"]`, `create_cloudwatch_log_group = true`, `cloudwatch_log_group_retention_in_days = var.log_retention_days`, `cloudwatch_log_group_kms_key_id = aws_kms_key.logs.arn` |
| OIDC | `enable_irsa = true` (FR-17) |
| Auth | `authentication_mode = "API"`; no `aws-auth` ConfigMap, no kubernetes provider (ADR-05) |
| Admin access | `enable_cluster_creator_admin_permissions = false` (avoids `aws_iam_session_context` live lookup); explicit `access_entries` built from `var.cluster_admin_principal_arns` (list, may be empty in tests) with `AmazonEKSClusterAdminPolicy`, cluster scope |
| Self-managed add-ons | `bootstrap_self_managed_addons = false` so managed add-ons own CNI, kube-proxy, CoreDNS |
| SG | module-managed cluster and node SGs, recommended rules only (see section 8) |

Logs CMK (`kms.tf`, raw resource): `enable_key_rotation = true`, `deletion_window_in_days = 30`, policy: account root (via `aws_caller_identity`), plus `logs.<region>.amazonaws.com` allowed `Encrypt*/Decrypt*/ReEncrypt*/GenerateDataKey*/Describe*` with condition `kms:EncryptionContext:aws:logs:arn` like `arn:<partition>:logs:<region>:<account>:log-group:*`. One key serves control-plane and flow log groups.

Add-ons (`cluster_addons` in the EKS module, FR-19..21); versions via `var.addon_versions` (object, defaults pinned and compatible with 1.31, verified in T-01):

| Add-on | Ordering | IRSA | Notes |
|--------|----------|------|-------|
| `vpc-cni` | `before_compute = true` | `service_account_role_arn = aws_iam_role.vpc_cni.arn` | `resolve_conflicts_on_create/update = "OVERWRITE"` |
| `kube-proxy` | `before_compute = true` | none | |
| `coredns` | after node groups (default) | none | `configuration_values` tolerations for `CriticalAddonsOnly` |
| `aws-ebs-csi-driver` | after node groups | `aws_iam_role.ebs_csi.arn` | `configuration_values` `controller.tolerations` for the system taint |

The IRSA roles depend only on `module.eks.oidc_provider_arn`/issuer, which do not depend on add-ons, so Terraform's attribute-level graph has no cycle (this is the upstream-documented pattern).

## 4. Node groups (FR-10..16, FR-22)

All three are `eks_managed_node_groups` in private subnets, AMI `AL2023_x86_64_STANDARD`, module-managed launch template (`use_custom_launch_template = true`).

Common launch template settings:
- `metadata_options = { http_endpoint = "enabled", http_tokens = "required", http_put_response_hop_limit = 1 }` (FR-14). Hop limit 1: pods cannot reach IMDS; all pod AWS access goes through IRSA. If a workload needs IMDS the documented escape is `2` via `var.imds_hop_limit` (validated 1 or 2).
- `block_device_mappings`: `/dev/xvda`, `gp3`, `volume_size = var.node_disk_size_gb` (default 50), `encrypted = true`, `kms_key_id = var.node_ebs_kms_key_arn` (default `null` = AWS-managed `aws/ebs`, D4), `delete_on_termination = true`.
- `enable_monitoring = true`; no SSH key; no remote access.
- Node IAM role: module-created per group, `iam_role_attach_cni_policy = false`, `iam_role_additional_policies = {}`; result is exactly `AmazonEKSWorkerNodePolicy` + `AmazonEC2ContainerRegistryReadOnly` (FR-22).
- Subnets tagged for discovery as in section 2 (FR-16).

| Group | Capacity | Instance types (variable) | Min / desired / max | Labels | Taints |
|-------|----------|---------------------------|----------------------|--------|--------|
| `system` | ON_DEMAND | `["t3.medium"]` (`system_instance_types`) | 2 / 2 / 2 (fixed; `system_size`) | `workload=system` | `CriticalAddonsOnly=true:NoSchedule` |
| `general` | ON_DEMAND | `["m6i.large"]` (`general_instance_types`) | 1 / 2 / 4 (validated `min < max`, `min <= desired <= max`) | `workload=general` | none |
| `spot` | SPOT | `["m6i.large","m5.large","m5a.large"]` (`spot_instance_types`, validated >= 2 distinct) | 0 / 1 / 5 | `workload=batch` | none (F7) |

Spot strategy (ADR-02): managed node groups with SPOT use `price-capacity-optimized` allocation automatically; diversification via 3 similar-size types across families; isolation only via `workload=batch` label so batch jobs must opt in with `nodeSelector`; spot is never used for `system` or `general`. `desired_size` is set; the module's default `ignore_changes` on `desired_size` is kept, so Karpenter or humans scaling does not cause drift.

Karpenter-ready (D2, D9): the `system` group is where the Karpenter controller will run (tolerates the taint, on-demand); Karpenter-launched nodes use the role from section 6 and discover subnets and the node SG by `karpenter.sh/discovery`. No cluster-autoscaler tags or role.

## 5. IAM / IRSA matrix (FR-17, FR-18, FR-20, FR-22, FR-27, FR-28, NFR-04)

Trust policy shape for every IRSA role (OIDC provider from `module.eks`): `sts:AssumeRoleWithWebIdentity`, `Principal.Federated = oidc_provider_arn`, `StringEquals` on `<issuer>:sub = system:serviceaccount:<ns>:<sa>` and `<issuer>:aud = sts.amazonaws.com`. No `StringLike`, no wildcards.

| Role | Created by | Service account | Permissions | Least-privilege notes |
|------|-----------|-----------------|-------------|------------------------|
| `<name>-vpc-cni` | raw (`iam_irsa.tf`) | `kube-system:aws-node` | AWS managed `AmazonEKS_CNI_Policy` | AWS-managed, action-scoped; no `*:*`. IPv4 only. |
| `<name>-ebs-csi` | raw | `kube-system:ebs-csi-controller-sa` | AWS managed `AmazonEBSCSIDriverPolicy`; if `node_ebs_kms_key_arn != null`, one inline policy with `kms:CreateGrant`, `kms:Encrypt/Decrypt/ReEncrypt*/GenerateDataKey*/DescribeKey` limited to that key ARN | CMK policy conditional (`count`). |
| `<name>-karpenter-controller` | `module "karpenter"` | `karpenter:karpenter` (`irsa_namespace_service_accounts`) | Module policy (Karpenter v1): EC2 launch/terminate gated by `aws:RequestTag`/`ec2:ResourceTag` on `kubernetes.io/cluster/<name>` and `karpenter.sh/*`; `iam:PassRole` only on the node role; SQS `ReceiveMessage/DeleteMessage/GetQueueUrl/GetQueueAttributes` only on the interruption queue; `eks:DescribeCluster` on this cluster; instance-profile actions scoped by tag | Read-only `ec2:Describe*` and `pricing:GetProducts` need `Resource: *` (specific actions, not `*:*`); documented checkov skip. |
| Karpenter node role + instance profile | `module "karpenter"` | n/a (EC2) | `AmazonEKSWorkerNodePolicy`, `AmazonEC2ContainerRegistryReadOnly` only: `node_iam_role_attach_cni_policy = false`, `node_iam_role_additional_policies = {}`, `create_instance_profile = true` | No SSM, no CNI (CNI via IRSA). Registered via `create_access_entry = true` (type `EC2_LINUX`). |
| Managed node group roles (x3) | `module "eks"` | n/a | `AmazonEKSWorkerNodePolicy`, `AmazonEC2ContainerRegistryReadOnly` | FR-22. Access entries auto-created by EKS for managed groups. |
| EKS cluster role | `module "eks"` | n/a | `AmazonEKSClusterPolicy`, `AmazonEKSVPCResourceController` (module defaults) | Service-linked behaviour; accepted. |
| Flow log role | `module "vpc"` | n/a | `logs:CreateLogStream/PutLogEvents/DescribeLogStreams` on the flow log group ARN | Module default; verify no `*` resource (T-05). |

Karpenter interruption (FR-28): `module "karpenter"` creates the SQS queue (`queue_name = <name>`, SSE-SQS enabled via `queue_managed_sse_enabled = true`, 5-min `message_retention_seconds`), a queue policy allowing only `events.amazonaws.com` and `sqs.amazonaws.com` `SendMessage`, with `aws:SecureTransport` deny, and EventBridge rules for spot interruption, rebalance recommendation, instance state-change and Health scheduled change events, each targeting the queue.

Cluster access: Karpenter node role and `var.cluster_admin_principal_arns` become EKS access entries (`authentication_mode = "API"`); `aws-auth` is not used.

## 6. State backend (FR-05, A4)

`backend.tf` contains a fully commented example, never initialised by anything in the repo:

```hcl
# terraform {
#   backend "s3" {
#     bucket         = "<state-bucket>"          # created out of band
#     key            = "eks/001/terraform.tfstate"
#     region         = "ap-south-1"
#     encrypt        = true
#     kms_key_id     = "<state-kms-key-arn>"
#     dynamodb_table = "<lock-table>"            # or use_lockfile = true on Terraform >= 1.10
#   }
# }
```

Reason for commenting rather than an `.example` file: nothing to override in tests, no `-backend=false` footgun, and the shape is reviewed in the same place operators will edit. Bucket/table creation is out of scope. Workflow: operator uncomments and runs `terraform init` in their own account (docs stage).

## 7. Variables and outputs contract

Required (no default): `public_access_cidrs`, `cluster_name`. Everything else has a default. All variables have `type` and `description`; validations noted.

| Variable | Type | Default | Validation |
|----------|------|---------|------------|
| `region` | string | `ap-south-1` | non-empty |
| `azs` | list(string) | `null` | if set: length 3, distinct, each starts with `region` |
| `cluster_name` | string | none | `^[a-zA-Z][a-zA-Z0-9-]{0,99}$` |
| `kubernetes_version` | string | `1.31` | `^1\.[0-9]{2}$` |
| `vpc_cidr`, `private_subnet_cidrs`, `public_subnet_cidrs` | string / list | section 2 | valid CIDRs, length 3 |
| `public_access_cidrs` | list(string) | **none** | non-empty, valid CIDRs, no `0.0.0.0/0` unless `allow_unrestricted_public_access` |
| `allow_unrestricted_public_access` | bool | `false` | n/a |
| `cluster_admin_principal_arns` | list(string) | `[]` | ARN regex |
| `kms_key_administrators` | list(string) | `[]` | ARN regex |
| `log_retention_days` | number | `30` | one of CloudWatch's allowed values |
| `node_ebs_kms_key_arn` | string | `null` | null or KMS key ARN |
| `node_disk_size_gb` | number | `50` | 20..500 |
| `imds_hop_limit` | number | `1` | 1 or 2 |
| `system_instance_types`, `general_instance_types`, `spot_instance_types` | list(string) | section 4 | non-empty; spot >= 2 distinct |
| `system_size`, `general_scaling`, `spot_scaling` | object({min, desired, max}) | section 4 | `min <= desired <= max`; general `min < max` |
| `addon_versions` | object (4 strings) | pinned | non-empty |
| `tags` | map(string) | `{}` | n/a |
| `offline_plan` | bool | `false` | test hook, see section 9 |

Outputs (`outputs.tf`, none `sensitive`, none secret): `cluster_name`, `cluster_endpoint`, `cluster_oidc_issuer_url`, `oidc_provider_arn`, `node_group_names` (keys of the 3 groups), `vpc_id`, `private_subnet_ids`, `public_subnet_ids`, `karpenter_node_role_name`, `karpenter_controller_role_arn`, `karpenter_queue_name`, `irsa_subjects` (plan-known map role to `namespace:serviceaccount`, used by tests). `cluster_certificate_authority_data` is deliberately not exposed (FR-24).

## 8. Security controls mapped to checkov

Scan command: `checkov -d terraform --download-external-modules true --framework terraform --compact` (module resources are scanned). NFR-08 requires no HIGH failures; skips live in `.checkov.yaml` with justification (NFR-10).

| Control | Requirement | Checkov check(s) | Expected result |
|---------|-------------|------------------|-----------------|
| Secrets envelope encryption with CMK | FR-08 | CKV_AWS_58, CKV_AWS_7 (rotation) | pass |
| Control-plane log types | FR-09 | CKV_AWS_37 | pass |
| Log group KMS and retention | FR-09, FR-23 | CKV_AWS_158, CKV_AWS_66 | pass |
| Log retention at least 1 year | D6 (30 d) | CKV_AWS_338 | **skip**: retention is a cost/compliance variable, default 30 d per D6; operators can raise it |
| Public endpoint not open | FR-07 | CKV_AWS_38 | pass (CIDRs required) |
| Public endpoint disabled | D8 | CKV_AWS_39 | **skip**: public endpoint intentionally enabled, restricted by CIDR (ADR-03) |
| IMDSv2 required | FR-14 | CKV_AWS_79, CKV_AWS_341 (hop limit <= 1) | pass at hop limit 1 |
| EBS encrypted | FR-15 | CKV_AWS_8, CKV_AWS_189 | pass for encrypted = true; CKV_AWS_189 (CMK required) **skip**: AWS-managed default per D4 |
| VPC flow logs | FR-23 | CKV2_AWS_11 | pass |
| Default SG closed | NFR-05 | CKV2_AWS_12 | pass |
| Public IP on launch | FR-02 | CKV_AWS_130 | **skip**: public subnets host the NAT gateway and ELBs by design |
| No open ingress | NFR-05 | CKV_AWS_24, 25, 260, 277 | pass (only cluster API CIDRs) |
| Node egress `0.0.0.0/0` | NFR-05 allows | CKV_AWS_382 | **skip**: nodes need egress through NAT for ECR, STS, EC2 and EKS APIs; VPC endpoints are out of scope |
| IAM no wildcard admin | NFR-04 | CKV_AWS_289, 290, 286, 287, 288, 355, 109, 110, 111 | pass for own policies; module-provided Karpenter read-only `Resource: *` **skip**-per-resource with justification |
| SQS encryption | FR-28 | CKV_AWS_27 | pass (SSE-SQS) |
| Pinned module versions | NFR-02 | CKV_TF_1/2 (tag/commit hash for module source) | **skip** CKV_TF_1: registry modules use exact version constraints, not git commit hashes; `.terraform.lock.hcl` covers providers |

Exact check IDs are confirmed against the installed checkov in T-12; any ID listed here that does not fire is dropped, any new HIGH finding is fixed before it is skipped.

## 9. Testability for plan-only Terratest (NFR-09, FR-29)

Isolation rules:
1. `providers.tf` holds the only `provider "aws"` block and no other file configures a provider. Tests may drop a `providers_override.tf` into a temp copy (Terraform override-file merge) without editing sources.
2. `backend.tf` holds only comments, so `InitAndPlan*` never contacts S3.
3. No `aws_availability_zones`, `aws_ami`, `aws_eks_cluster_auth`, `aws_ssm_parameter`, `aws_iam_session_context` lookups in our code. Region, AZs and every CIDR are variables. `enable_cluster_creator_admin_permissions = false` avoids the module's `aws_iam_session_context`.
4. Remaining unavoidable live data sources: `aws_caller_identity` (ours and the module's) and `aws_partition`/`aws_region`/`aws_iam_policy_document` (offline).
5. Offline switch: `providers.tf` sets, from `var.offline_plan` (default `false`), `skip_credentials_validation`, `skip_requesting_account_id`, `skip_metadata_api_check`, `skip_region_validation`, and uses `access_key`/`secret_key` only via environment variables (never in code). Tests set fake `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY` and `offline_plan = true`.
6. Fallback if (4) still fails offline (T-02 spike decides): the test starts a local stub on `127.0.0.1` for STS `GetCallerIdentity` and sets `AWS_ENDPOINT_URL_STS` to it. No code change in `terraform/`; no real AWS contact in either path.

Assertion approach: `InitAndPlanAndShowWithStruct` and inspect `resource_changes`, `planned_values` and `configuration`. Values unknown until apply (ARNs, issuer) cannot be asserted from `after`; therefore:
- IRSA `sub`/`aud` (FR-18): assert `configuration` expressions of the trust policies contain the exact service account string and `sts.amazonaws.com`, and assert the plan-known `irsa_subjects` output.
- Subnets, NAT count, node group settings, taints, labels, capacity types, launch template `metadata_options`, EBS `encrypted`, log types, retention, KMS rotation, add-on names, queue and EventBridge rule counts are known at plan time and asserted from `planned_values`.
- Negative tests: `public_access_cidrs = ["0.0.0.0/0"]` fails validation; two-AZ list fails; single spot instance type fails (plan-only error assertions via `InitAndPlanE`).

Sandbox plan (FR-29, AC-06): human-run, outside Terratest, credentials from the operator's environment; `terraform plan -var-file=terraform.tfvars.example`; `offline_plan = false`. Agents never run it (NFR-12).

## 10. Cost estimate (ap-south-1, on-demand, 730 h/month, indicative)

| Item | Basis | USD/month |
|------|-------|-----------|
| EKS control plane | $0.10/h | ~73 |
| NAT gateway + EIP | ~$0.056/h + $0.005/h | ~45 (+ $0.056/GB processed) |
| `system` 2 x t3.medium | ~$0.045/h each | ~66 |
| `general` 2 x m6i.large | ~$0.10/h each | ~145 |
| `spot` 1 x m6i.large | ~65-70% discount | ~25 |
| EBS gp3 50 GB x 5 nodes | ~$0.09/GB | ~22 |
| KMS (2 CMKs) + requests | $1 each | ~3 |
| CloudWatch Logs (audit, flow logs) ingest + storage | usage-based | 5-40 |
| SQS + EventBridge | negligible | <1 |
| Total idle baseline | | **~385-420** |
| Range with scaling to max and traffic | general 4 nodes, spot 5 nodes, 500 GB NAT egress | **~500-800** |

Prices are approximate and must be rechecked with the AWS pricing calculator at review time. Plan-only work incurs no cost.

## 11. Risks

| ID | Risk | Mitigation |
|----|------|------------|
| K-1 | Single NAT AZ failure (R1) | Accepted, documented, variable path to per-AZ NAT later |
| K-2 | Offline plan still hits STS through module data sources (F3) | T-02 spike; stub endpoint fallback |
| K-3 | Module version drift or breaking change in eks 20.x Karpenter submodule inputs | Exact pins; T-01 verifies inputs named here against pinned source; plan lists inputs by intent not by assumption |
| K-4 | Karpenter submodule policy has `Resource: *` read actions and may attach SSM policy by default | Override additional policies to `{}`; per-resource checkov skips with justification |
| K-5 | Spot nodes receive non-batch pods (no taint) | Label-only per spec; follow-up to add `spot` taint; documented |
| K-6 | Add-on versions incompatible with 1.31 | T-01 queries `describe-addon-versions` (read-only, human) and pins; validation non-empty |
| K-7 | Public endpoint misconfigured | Required variable, validation, F2 guard |
| K-8 | Hop limit 1 breaks workloads using IMDS | Documented; `imds_hop_limit` variable |
| K-9 | CMK for EBS selected later without grants for node role/EBS CSI | Conditional inline policy on EBS CSI role; documented |
| K-10 | Logs CMK policy mistakes cause log group creation failure at apply (not caught by plan) | Policy reviewed against AWS doc pattern; sandbox plan cannot catch it; flagged for first real apply by owner |
| K-11 | Karpenter v1 IAM permissions differ from controller version operators install | Version of Karpenter controller is out of scope; documented compatibility note |

## 12. Implementation tasks (ordered, mapped to requirement IDs)

| Task | Description | Requirements | Story |
|------|-------------|--------------|-------|
| T-01 | `versions.tf`, exact pins (terraform, aws, modules), add-on version research (human `describe-addon-versions`), `.terraform.lock.hcl` committed, `terraform init -backend=false` for lock generation only | NFR-01, NFR-02, FR-01, FR-06, FR-19 | s1, s5 |
| T-02 | `providers.tf`, `backend.tf`, `variables.tf` skeleton with `region`, `azs`, `offline_plan`; offline-plan spike proving `terraform plan` with fake credentials on a stub config | NFR-09, FR-05, NFR-06 | s1 |
| T-03 | Network: `vpc.tf`, `locals.tf` AZ derivation, CIDR variables and validation, tags, single NAT, default SG lockdown | FR-01..04, NFR-03, NFR-05, NFR-07 | s1 |
| T-04 | `kms.tf` logs CMK; flow logs wiring in `vpc.tf` | FR-23, NFR-04 | s5 |
| T-05 | `eks.tf`: cluster, endpoint, secrets CMK, logging, OIDC, access entries, security group rules | FR-06..09, FR-17, NFR-04, NFR-05 | s2 |
| T-06 | `node_groups.tf`: 3 groups, launch template, IMDSv2, EBS encryption, taints, labels, discovery tags | FR-10..16, FR-22 | s3 |
| T-07 | `iam_irsa.tf`: vpc-cni and ebs-csi IRSA roles | FR-18, NFR-04 | s4 |
| T-08 | Add-ons in `eks.tf` with IRSA ARNs, tolerations, ordering | FR-19..21 | s4 |
| T-09 | `karpenter.tf`: controller IRSA, node role/profile/access entry, SQS, EventBridge | FR-18, FR-27, FR-28, FR-16 | s3, s4 |
| T-10 | `outputs.tf`, `terraform.tfvars.example` (placeholders only) | FR-24, FR-25, FR-29 | s5 |
| T-11 | Variable validations review and negative cases | NFR-06, FR-07, FR-13 | s5 |
| T-12 | `.tflint.hcl`, `.checkov.yaml` with justified skips; run `terraform fmt`, `validate`, `tflint`, `checkov`; fix failures | NFR-08, NFR-10, AC-01, AC-05 | s5 |
| T-13 | Terratest suite (tests stage): plan-only helpers, fake credentials, positive and negative assertions per AC-02; static checks for AC-03 | NFR-09, NFR-11, AC-02, AC-03 | all |
| T-14 | Docs stage: checks, backend, no-apply policy, NAT trade-off, hop limit | FR-26, FR-05, NFR-07, NFR-11, AC-04 | s5 |
| T-15 | Human sandbox plan with `terraform.tfvars.example` | FR-29, NFR-12, AC-06 | s5 |

Ownership note: per the repo policy each stage writes only to its own folder. `terraform/` tasks T-01..T-12 belong to the terraform stage, T-13 to `tests/`, T-14 to `docs/`.

## 13. Architecture decision records

### ADR-01: Community modules (vpc, eks, eks//karpenter) plus raw resources for the rest
- Context: FR-01 and FR-06 mandate `terraform-aws-modules/vpc` and `eks`. Karpenter prerequisites (node role, SQS, EventBridge, controller policy) are many fiddly resources.
- Decision: use the vpc and eks modules and the eks `karpenter` submodule (same pinned version). Write raw resources for the logs CMK and the two simple IRSA roles (vpc-cni, ebs-csi).
- Why raw for these: the trust policy `sub`/`aud` and attached managed policies are the exact thing the spec requires us to assert; two small roles are cheaper to read and test than an additional IAM submodule pin.
- Consequences: three module resources hide detail that checkov and tests must reach through `--download-external-modules` and plan JSON. Upgrades follow module changelogs. Rejected: all-raw (about 80 resources, high review cost, contradicts FR-01/FR-06); all-module including `iam-role-for-service-accounts-eks` (extra pin, less visible trust policy).

### ADR-02: Spot for the `batch` group only, label-isolated, diversified
- Context: FR-13 and R4.
- Decision: SPOT capacity only on `spot`; three similar-size types; min 0; no taint (per spec) and `workload=batch` label; `system` and `general` stay on-demand.
- Consequences: roughly 60-70% cheaper batch capacity; interruptions possible and handled by workload design plus the Karpenter-ready queue (future). Because no taint, non-batch pods could land there unless pinned elsewhere (K-5). Rejected: spot in `general` (availability risk for default workloads), single instance type (higher interruption rate, violates FR-13).

### ADR-03: API endpoint, private plus CIDR-restricted public
- Context: D8, FR-07, R2. Operators and the sandbox plan run from outside the VPC.
- Decision: private access enabled; public access enabled but `public_access_cidrs` is required, validated, and `0.0.0.0/0` additionally needs `allow_unrestricted_public_access = true`.
- Consequences: no bastion or VPN is required for the workshop; the surface is limited to operator CIDRs; checkov CKV_AWS_39 skipped with justification. Rejected: private-only (needs VPN/bastion, out of scope), public with default open (violates R2).

### ADR-04: Flat root module
- Context: single cluster, single environment, one team.
- Decision: one root module with themed files; no local child modules, no workspaces.
- Consequences: simplest for Terratest (one directory) and for checkov; reuse across environments requires a later refactor into a module, which is cheap because inputs are already variables.

### ADR-05: EKS access entries (`API` auth mode), no aws-auth, no kubernetes provider
- Decision: `authentication_mode = "API"`, access entries for admin principals and the Karpenter node role. No kubernetes/helm providers means plan needs no cluster connection (essential for offline plan).
- Consequences: no `aws-auth` ConfigMap drift; migration from `CONFIG_MAP` is irrelevant for a new cluster. Admin principals must be supplied (`cluster_admin_principal_arns`), otherwise nobody can access the cluster; documented and surfaced in `terraform.tfvars.example`.

### ADR-06: Add-ons managed through the EKS module with `before_compute`
- Decision: `vpc-cni` and `kube-proxy` before compute, `coredns` and `aws-ebs-csi-driver` after; IRSA roles raw and external to the module.
- Consequences: nodes can become Ready on first apply (CNI present); coredns and EBS CSI wait for nodes (FR-21) and tolerate the system taint.

### ADR-07: Karpenter-ready without Karpenter
- Decision (D2, D9): create only the IAM, queue, rules, access entry and discovery tags; controller installation is out of scope.
- Consequences: capacity today comes from the three managed groups; no cluster-autoscaler tags exist; adopting Karpenter later needs Helm install plus `EC2NodeClass`/`NodePool` only.
