---
id: "001-s1"
type: story
status: draft
source: intents/001-eks-cluster.md
approved_by: ""
---
# Story 001-s1: Network foundation (VPC, subnets, NAT, remote state)

## User value
As a platform engineer, I want a 3-AZ VPC with public and private subnets, NAT egress and a documented remote-state backend, so that the EKS cluster has a secure, correctly tagged network to run in and Terraform state can be shared safely.

## Acceptance criteria
1. The configuration creates one VPC using `terraform-aws-modules/vpc/aws` pinned to an exact version.
2. The plan contains exactly 3 public and 3 private subnets, one per AZ, across 3 distinct AZs in the configured region.
3. Region is a variable defaulting to `ap-south-1`; AZs are derived (not hardcoded account-specific values).
4. At least one NAT gateway is planned; private subnets route outbound traffic through it.
5. Public subnets carry `kubernetes.io/role/elb = 1`; private subnets carry `kubernetes.io/role/internal-elb = 1`; all subnets carry the `kubernetes.io/cluster/<name>` tag.
6. Terraform `required_version >= 1.9` and AWS provider `~> 5.x` are pinned in `versions.tf`.
7. An S3 backend block with state locking is documented (commented or example file) and not applied or initialised against real AWS.
8. No secrets or account IDs appear in code; an example `tfvars` exists with placeholder values.
9. `terraform fmt -check`, `terraform validate`, `tflint` and `checkov` (no HIGH findings) pass for this scope.
10. A plan-only Terratest asserts the subnet counts, AZ spread and ELB discovery tags using `InitAndPlan*` only and fake credentials.

## Dependencies
- Upstream: `intents/001-eks-cluster.md` (approved).
- None between stories; this story is first and blocks 001-s2, 001-s3 and 001-s4.

## Out of scope
- EKS control plane, node groups, IAM/IRSA, add-ons.
- VPC endpoints, flow logs (see 001-s5), Transit Gateway or peering.
- Applying the backend or creating the state bucket/lock table.
