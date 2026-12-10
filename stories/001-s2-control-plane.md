---
id: "001-s2"
type: story
status: draft
source: intents/001-eks-cluster.md
approved_by: ""
---
# Story 001-s2: EKS control plane with encryption and logging

## User value
As a platform engineer, I want an EKS control plane with a private endpoint, a restricted public endpoint, KMS secrets encryption and audit logging, so that the cluster API is reachable only by approved networks and secrets and logs are protected.

## Acceptance criteria
1. An EKS cluster is planned via `terraform-aws-modules/eks/aws` pinned to an exact version, placed in the private subnets from 001-s1.
2. Kubernetes version is a variable defaulting to `1.31`.
3. Private endpoint access is enabled; public endpoint access is enabled only with `public_access_cidrs` supplied by a variable that has no `0.0.0.0/0` default.
4. A customer-managed KMS key with rotation enabled is planned and used for Kubernetes secrets encryption.
5. Control-plane logging enables at least `api`, `audit`, `authenticator`, `controllerManager` and `scheduler`; the log group has a retention period set and is KMS-encrypted.
6. Cluster IAM role and cluster security group are least-privilege; no ingress open to `0.0.0.0/0` except as the explicit, variable-driven public endpoint CIDRs.
7. No secrets or account IDs are hardcoded; the KMS key policy uses data sources.
8. `terraform fmt -check`, `terraform validate`, `tflint` and `checkov` (no HIGH findings) pass.
9. A plan-only Terratest asserts the K8s version, endpoint settings, secrets encryption config and enabled log types using `InitAndPlan*` only.

## Dependencies
- 001-s1 (VPC and private subnets).

## Out of scope
- Managed node groups (001-s3), IRSA roles and add-ons (001-s4).
- Public endpoint CIDR values for real environments.
- Cluster access entries beyond the minimum creator/admin needed for plan.
