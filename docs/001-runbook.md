---
id: "001"
type: docs
status: draft
source: "terraform/ (variables.tf, eks.tf, nodegroups.tf, addons.tf, iam.tf, kms.tf, karpenter.tf, backend.tf); plans/001-eks-cluster.md sections 4, 9, 11; specs/001-eks-cluster.md section 5; reviews/001-eks-cluster.md; tests/terratest/README.md"
approved_by: ""
---
# Runbook

Operator procedures for the EKS cluster in `terraform/`. This repository never runs `apply` or `destroy`, so every step that changes real infrastructure is performed by a human outside this repo.

Steps marked **[not in code]** are general operator practice. The code does not implement them and they have not been verified against this configuration. Confirm them before you act on them.

## Before any change

1. Confirm the cluster is in the state you expect: `terraform state list` against the configured backend, and the most recent plan.
2. Run the static checks from [overview: how to plan](001-README.md#how-to-plan).
3. Run `terraform plan -out=tfplan` against the real backend. Read the plan in full before you apply it.
4. Note the blockers that are still open: B-1 (Kubernetes version) and B-2 (live STS during plan). Both are listed in the [overview](001-README.md#status-not-yet-approved).

## Upgrade Kubernetes

The code has one version knob, `kubernetes_version`, and one set of add-on versions, `addon_versions`. Both must move together.

1. Confirm the target version is supported and that each add-on version you pick exists for it: `aws eks describe-addon-versions --kubernetes-version <target>` **[not in code]**. The `addon_versions` description requires this check before apply.
2. Set `kubernetes_version` and the four `addon_versions` values in `terraform.tfvars`.
3. Run `terraform plan` and check the cluster version, add-on versions and node group changes.
4. Node groups follow the cluster version through the EKS module **[ASSUMPTION: confirm in the plan that the node group version changes as expected]**. The code sets no `update_config` and no AMI release version.
5. Apply is a human decision and happens outside this repo.

Things the code does not do:

- It does not enforce a version floor. Any `1.NN` is accepted (B-1).
- It does not order control-plane upgrades before node upgrades beyond what Terraform's dependency graph gives.
- It does not set a maximum unavailable value for node updates.

## Scale node groups

Scaling bounds are variables, so most changes are a `terraform.tfvars` edit followed by a plan:

| Group | Variable | Constraint |
|-------|----------|------------|
| `system` | `system_size` | `min <= desired <= max`. The design fixes it at 2 / 2 / 2. |
| `general` | `general_scaling` | `min < max` and `min <= desired <= max` |
| `spot` | `spot_scaling` | `min <= desired <= max`. Min 0 is allowed. |

The `system` group is fixed by design (spec FR-11: a small, fixed group for critical add-ons). Change it only with a plan review.

**`desired_size` is not managed after creation.** The pinned EKS module sets `ignore_changes` on `scaling_config[0].desired_size` for managed node groups (verified in the module source). Changing a `desired` value in `tfvars` changes the plan only for `min` and `max`. To change the live desired count, use an operator action such as `aws eks update-nodegroup-config` **[not in code]**, or a cluster autoscaler once one exists (out of scope).

Changing instance types (`*_instance_types`) changes the node group's launch template, and nodes may be replaced as a result **[ASSUMPTION: confirm in the plan]**. Check the plan for replacement before you apply it, and plan the rollout **[not in code]**.

## Rotate

| What | How | Status |
|------|-----|--------|
| CMK material (secrets key and logs key) | Automatic annual rotation, `enable_key_rotation = true` on both keys | In code |
| IRSA credentials | Pods get short-lived web identity tokens from the cluster OIDC provider. The code creates no static access keys. Restart a pod to pick up a new projected token. | In code (no static keys exist) |
| Node AMI | Not pinned in code. A replacement node gets whichever AL2023 AMI EKS currently returns for the cluster version. Rolling nodes is an operator action: drain, then replace **[not in code]**. | Partly in code |
| Add-on versions | Edit `addon_versions`, then plan and apply | In code |
| Admin access | Edit `cluster_admin_principal_arns` (access entries), then plan and apply | In code |
| Operator endpoint CIDRs | Edit `public_access_cidrs`, then plan and apply | In code |

## Destroy

The repository has no destroy tooling, and its policy forbids destroy in tests. A destroy is a human decision that needs explicit approval for that specific run. Before running `terraform destroy` against a real account **[not in code]**:

1. Delete workloads and any load balancers in the public subnets. Their ENIs block subnet and VPC deletion.
2. Confirm the secrets encryption key is no longer needed. Deleting the key makes encrypted Kubernetes secrets unreadable. The logs key has a 30-day deletion window (`deletion_window_in_days = 30`).
3. Decide what happens to CloudWatch log data. Destroy removes the log groups and their contents, subject to the retention settings.
4. Remove the state bucket and lock table only if you created them for this stack. They are created out of band, not by this configuration.

Then run `terraform plan -destroy -out=destroy.tfplan` and review it. Run `terraform destroy` only after the review.

## Troubleshooting

### Plan and validation errors

| Symptom | Cause and fix |
|---------|---------------|
| `kubernetes_version must look like 1.35.` | Use the `1.NN` format. |
| `0.0.0.0/0 is rejected in public_access_cidrs unless allow_unrestricted_public_access is true.` | Use operator CIDRs. Set the opt-in only if the API should be world-reachable. |
| `public_access_cidrs must be a non-empty list of valid IPv4 CIDRs.` | `public_access_cidrs` is required and has no default. |
| `vpc_cidr must be a valid IPv4 CIDR with prefix length between 16 and 24.` | Use a /16 to /24 VPC. |
| `private_subnet_cidrs must have exactly three valid IPv4 CIDRs...` | Pass exactly three CIDRs, each /16 or longer than `vpc_cidr` and at most /28. |
| `azs must be null or three distinct zones, each starting with var.region.` | Use three distinct zones that start with the region name, or set `azs = null`. |
| `log_retention_days must be a value CloudWatch Logs accepts...` | Use a CloudWatch retention value, for example 30 or 365. |
| `general_scaling must satisfy min < max and min <= desired <= max.` | Fix the bounds. |
| `spot_instance_types must contain at least two distinct instance types.` | Add a second distinct type. |
| `cluster_name must start with a letter...` | Use at most 38 characters, starting with a letter. |
| Plan fails with `InvalidClientTokenId` or an STS error at `data.aws_caller_identity` | Known issue **B-2**. The data source calls STS even with fake credentials. In the sandbox, use real operator credentials. Terratest fails in this way until B-2 is fixed. |

### Cluster access

| Symptom | Cause and fix |
|---------|---------------|
| Nobody can run `kubectl` | `cluster_admin_principal_arns` is empty by default, and `authentication_mode = "API"` has no `aws-auth` fallback (ADR-05). Add at least one principal and re-plan. |
| Operators cannot reach the API endpoint | Their address is not in `public_access_cidrs`, or they are outside the VPC and the public endpoint is restricted. Add the CIDR and re-plan. |

### Workloads and nodes

| Symptom | Cause and fix |
|---------|---------------|
| A pod cannot reach IMDS, or an app fails to get node credentials | Expected at `imds_hop_limit = 1`. Use IRSA. If a workload truly needs IMDS, set `imds_hop_limit = 2` and record the reason. |
| `coredns` or `ebs-csi-controller` stays Pending | Check the system group is healthy. Both tolerate `CriticalAddonsOnly`, so they should schedule there. Check the node group status in the EKS console. |
| EBS volumes do not mount for pods on system nodes | Open finding **M-4**. Only the EBS CSI controller has the system toleration. The node DaemonSet does not, and this is unverified. Check the add-on schema before you rely on system nodes for EBS-backed pods. |
| Non-batch pods run on spot nodes | Expected. The spot group is isolated by label only, with no taint (K-5). Batch workloads must opt in with a `nodeSelector` on `workload=batch`. |
| Add-on changes you made by hand are gone | Expected. All add-ons use `resolve_conflicts = OVERWRITE` (m-7). Put changes in code. |
| A subnet outside `vpc_cidr` passes plan and fails at apply | Open finding **M-3**. Containment and overlap checks are not yet implemented. Check the CIDRs by hand. |

### Logging and security

| Symptom | Cause and fix |
|---------|---------------|
| CloudWatch log group creation fails at apply | Risk **K-10**: the logs CMK policy is only checked against the AWS documentation pattern. A sandbox plan cannot catch this. Check the first real apply closely. |
| Checkov prints `Unable to load module (terraform-aws-modules/kms/aws)` | Seen in the review run. It is a warning, not a result. Re-run in CI to confirm. |

### Tests

| Symptom | Cause and fix |
|---------|---------------|
| `go test` fails at `basePlan` | Expected. See B-2 and `tests/terratest/README.md`. |
| Negative test for `kubernetes_version` 1.31 or 1.34 fails | Expected. The code accepts those versions (B-1). |
| CI Go version mismatch | CI uses Go 1.22. The module needs Go 1.23 (review M-5). |

## Related

- [Architecture](001-architecture.md)
- [Variables and outputs](001-variables-outputs.md)
- [Security and cost](001-security-and-cost.md)
