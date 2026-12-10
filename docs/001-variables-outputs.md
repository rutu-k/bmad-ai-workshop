---
id: "001"
type: docs
status: draft
source: "terraform/variables.tf, terraform/outputs.tf, terraform/terraform.tfvars.example; specs/001-eks-cluster.md (FR-24, NFR-06); reviews/001-eks-cluster.md"
approved_by: ""
---
# Variables and outputs

Generated from `terraform/variables.tf` and `terraform/outputs.tf`. Defaults and validation messages are copied from the code. `Required` means there is no default. Validation messages are the exact text Terraform prints.

## Inputs

### Required

| Name | Type | Validation | Description |
|------|------|------------|-------------|
| `cluster_name` | `string` | Starts with a letter; letters, digits and hyphens; at most 38 characters | EKS cluster name. Also prefixes IAM role names, so it is kept short. |
| `public_access_cidrs` | `list(string)` | Non-empty; every entry a valid IPv4 CIDR; `0.0.0.0/0` only with `allow_unrestricted_public_access = true` | CIDRs allowed to reach the public EKS API endpoint. |

### Network

| Name | Type | Default | Validation | Description |
|------|------|---------|------------|-------------|
| `region` | `string` | `"ap-south-1"` | Must look like an AWS region name | AWS region for every resource. |
| `azs` | `list(string)` | `null` | `null`, or exactly 3 distinct zones, each starting with `region` | Null derives `<region>a`, `<region>b`, `<region>c`. |
| `vpc_cidr` | `string` | `"10.0.0.0/16"` | Valid IPv4 CIDR with prefix 16 to 24 | VPC CIDR. |
| `private_subnet_cidrs` | `list(string)` | `["10.0.0.0/20", "10.0.16.0/20", "10.0.32.0/20"]` | Exactly 3; each a valid CIDR with prefix between `vpc_cidr`'s and /28 | Private subnets for nodes and pods. The code does not yet check containment in `vpc_cidr` or overlap (review M-3). |
| `public_subnet_cidrs` | `list(string)` | `["10.0.100.0/24", "10.0.101.0/24", "10.0.102.0/24"]` | Same as `private_subnet_cidrs` | Public subnets for the NAT gateway and load balancers. Same containment and overlap gap. |
| `allow_unrestricted_public_access` | `bool` | `false` | None | Explicit opt-in for `0.0.0.0/0` in `public_access_cidrs`. |

### Cluster and access

| Name | Type | Default | Validation | Description |
|------|------|---------|------------|-------------|
| `kubernetes_version` | `string` | `"1.35"` | Must look like `1.35` (`^1\.[0-9]{2}$`) | EKS minor version. **No minimum is enforced.** The spec and plan say `1.31` (review B-1). |
| `cluster_admin_principal_arns` | `list(string)` | `[]` | Each must be an IAM role or user ARN | Principals granted `AmazonEKSClusterAdminPolicy`. Empty means no human admin access. |
| `kms_key_administrators` | `list(string)` | `[]` | Each must be an IAM role or user ARN | Principals who administer the secrets KMS key. |
| `log_retention_days` | `number` | `30` | One of the values CloudWatch Logs accepts | Retention for control-plane and flow log groups. |

### Encryption and nodes

| Name | Type | Default | Validation | Description |
|------|------|---------|------------|-------------|
| `node_ebs_kms_key_arn` | `string` | `null` | Null, or a KMS key ARN | Customer-managed key for node EBS volumes. Null uses `aws/ebs`. |
| `node_disk_size_gb` | `number` | `50` | Between 20 and 500 | Root volume size for every node. |
| `imds_hop_limit` | `number` | `1` | `1` or `2` | IMDSv2 hop limit. 1 blocks pods from IMDS; 2 is the documented escape hatch. |

### Node groups

| Name | Type | Default | Validation | Description |
|------|------|---------|------------|-------------|
| `system_instance_types` | `list(string)` | `["t3.medium"]` | Not empty | Instance types for the on-demand `system` group. |
| `general_instance_types` | `list(string)` | `["m6i.large"]` | Not empty | Instance types for the on-demand `general` group. |
| `spot_instance_types` | `list(string)` | `["m6i.large", "m5.large", "m5a.large"]` | At least 2 distinct types | Instance types for the `spot` group. |
| `system_size` | `object({min, desired, max})` | `{min = 2, desired = 2, max = 2}` | `min <= desired <= max` | Fixed size of the `system` group. |
| `general_scaling` | `object({min, desired, max})` | `{min = 1, desired = 2, max = 4}` | `min < max` and `min <= desired <= max` | Bounds for `general`. |
| `spot_scaling` | `object({min, desired, max})` | `{min = 0, desired = 1, max = 5}` | `min <= desired <= max` | Bounds for `spot`. |

### Add-ons and labels

| Name | Type | Default | Validation | Description |
|------|------|---------|------------|-------------|
| `addon_versions` | `object({vpc_cni, kube_proxy, coredns, ebs_csi})` | `vpc_cni = "v1.23.2-eksbuild.12"`, `kube_proxy = "v1.35.3-eksbuild.69"`, `coredns = "v1.14.7-eksbuild.35"`, `ebs_csi = "v1.69.0-eksbuild.1"` | Each entry non-empty | Managed add-on versions. The description says to confirm with `aws eks describe-addon-versions` before apply. The defaults are on the 1.35 line (review B-1). |
| `project` | `string` | `"eks-platform"` | 1 to 128 characters | Value of the `Project` tag. |
| `environment` | `string` | `"sandbox"` | One of `sandbox`, `dev`, `staging`, `prod` | Value of the `Environment` tag. |
| `tags` | `map(string)` | `{}` | None | Extra tags merged into provider `default_tags`. |

### Test hook

| Name | Type | Default | Description |
|------|------|---------|-------------|
| `offline_plan` | `bool` | `false` | Sets the provider's `skip_credentials_validation`, `skip_requesting_account_id`, `skip_metadata_api_check` and `skip_region_validation`. Keep `false` for real plans. Note that `aws_caller_identity` still calls STS (B-2). |

### Example values

`terraform/terraform.tfvars.example` sets `region`, `cluster_name`, `environment`, `project`, `public_access_cidrs`, `cluster_admin_principal_arns`, `kms_key_administrators` and `tags`. All values are placeholders. Every other input keeps its default.

## Outputs

None is marked `sensitive`. None exposes a secret.

| Name | Description | Value source |
|------|-------------|--------------|
| `cluster_name` | EKS cluster name | `module.eks.cluster_name` |
| `cluster_endpoint` | EKS API server endpoint URL | `module.eks.cluster_endpoint` |
| `cluster_oidc_issuer_url` | OIDC issuer URL, used in IRSA trust conditions | `module.eks.cluster_oidc_issuer_url` |
| `oidc_provider_arn` | ARN of the IAM OIDC provider for IRSA | `module.eks.oidc_provider_arn` |
| `node_group_names` | Keys of the managed node groups: `system`, `general`, `spot` | `keys(module.eks.eks_managed_node_groups)` |
| `vpc_id` | VPC ID | `module.vpc.vpc_id` |
| `private_subnet_ids` | Private subnet IDs used by nodes and pods | `module.vpc.private_subnets` |
| `public_subnet_ids` | Public subnet IDs used by the NAT gateway and load balancers | `module.vpc.public_subnets` |
| `karpenter_node_role_name` | IAM role name for Karpenter-launched nodes | `module.karpenter.node_iam_role_name` |
| `karpenter_controller_role_arn` | IAM role ARN for the Karpenter controller (IRSA) | `module.karpenter.iam_role_arn` |
| `karpenter_queue_name` | SQS interruption queue name for Karpenter | `module.karpenter.queue_name` |
| `irsa_subjects` | Map of IRSA role to `namespace:serviceaccount`. Known at plan time, from `locals.tf`. | `local.irsa_subjects` |

`cluster_certificate_authority_data` is not exposed (FR-24). The `irsa_subjects` output is built from `locals.tf`, not read back from the trust policy. The Terratest suite therefore cannot use it to prove the rendered trust policy (review M-1).
