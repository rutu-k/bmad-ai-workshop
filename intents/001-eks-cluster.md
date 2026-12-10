id: "001"
type: intent
status: approved
---
# Intent: Production-style EKS cluster via Terraform

## Goal
A Terraform configuration that creates an Amazon EKS cluster with 3 managed node groups
and all supporting AWS resources.

## Constraints
- Region: ap-south-1 (variable), 3 AZs
- Kubernetes version: 1.31 (variable)
- Terraform >= 1.9, AWS provider ~> 5.x, pinned
- Prefer terraform-aws-modules (vpc, eks) pinned to exact versions
- Remote state: S3 backend with locking (backend block documented, not applied)
- No secrets or account IDs in code

## Required resources
- VPC: 3 public + 3 private subnets, NAT gateway, tags for ELB discovery
- EKS control plane: private + restricted public endpoint, KMS secrets encryption, control-plane logging
- Node groups: (1) system (on-demand, tainted, small), (2) general (on-demand, autoscaling),
  (3) spot (mixed instance types, labelled workload=batch)
- IAM: cluster/node roles, OIDC provider, IRSA roles for VPC CNI, EBS CSI, cluster-autoscaler (or Karpenter-ready)
- Add-ons: vpc-cni, coredns, kube-proxy, aws-ebs-csi-driver
- Security: IMDSv2 required, encrypted EBS, least-privilege IAM, security groups minimal

## Non-goals
- No `terraform apply`, no workload deployment, no CI/CD for apps

## Acceptance
- fmt, validate, tflint, checkov (no HIGH) and plan-only Terratest pass
- `terraform plan` succeeds in sandbox account with example tfvars