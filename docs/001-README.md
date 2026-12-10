---
id: "001"
type: docs
status: draft
source: "specs/001-eks-cluster.md, plans/001-eks-cluster.md, reviews/001-eks-cluster.md, terraform/, tests/terratest/"
approved_by: ""
---
# EKS cluster Terraform module (spec 001): overview and usage

Documentation index:

- [Overview and usage](001-README.md) (this file)
- [Architecture](001-architecture.md)
- [Variables and outputs](001-variables-outputs.md)
- [Runbook](001-runbook.md)
- [Security and cost](001-security-and-cost.md)

## Overview

`terraform/` is a flat root module that describes a production-style Amazon EKS cluster in one AWS region. It plans:

- a VPC with 3 public and 3 private subnets across 3 AZs, and one NAT gateway;
- an EKS control plane with secrets encryption, control-plane logging and an IAM OIDC provider;
- three managed node groups: `system`, `general` and `spot`;
- IRSA roles for VPC CNI, the EBS CSI driver and the Karpenter controller;
- managed add-ons: `vpc-cni`, `kube-proxy`, `coredns`, `aws-ebs-csi-driver`;
- Karpenter prerequisites: node role and instance profile, an SQS interruption queue and EventBridge rules. The Karpenter controller itself is not installed.

This repository only plans. Nothing in it runs `terraform apply` or `terraform destroy`. Real applies are an operator decision made outside this repository.

### Status: not yet approved

The review in [reviews/001-eks-cluster.md](../reviews/001-eks-cluster.md) is `changes-requested`. These two blockers are open:

| ID | Problem | Where it shows up |
|----|---------|-------------------|
| B-1 | The code defaults `kubernetes_version` to `1.35`, and the add-on defaults are the 1.35 line. The approved spec and plan say `1.31`. The code enforces no minimum version. | `terraform/variables.tf`; tests expect a `1.35` floor |
| B-2 | `data.aws_caller_identity` makes a live STS call at plan time, so plans cannot run offline. The Terratest suite therefore fails at its shared plan step and reaches the real STS endpoint. | `terraform/locals.tf`, `terraform/kms.tf`; `tests/terratest/README.md` |

These docs describe what the code does today. Where the spec or plan says something different, the docs say so. They do not assume either side of B-1 has been decided.

### In scope and out of scope

In scope: the Terraform configuration, plan-only Terratest, and the documentation in this folder.

Out of scope (from spec section 5): `apply` and `destroy`, workload deployment, CI/CD for applications, per-AZ NAT gateways, VPC endpoints, Transit Gateway, installing Karpenter or cluster-autoscaler, cluster-autoscaler IAM, extra add-ons (metrics-server, ALB controller), custom AMIs, node upgrade strategy, application IAM roles, the observability stack, and creating the state bucket or lock table.

## Prerequisites

| Item | Requirement | Source |
|------|-------------|--------|
| Terraform | `>= 1.9`. CI pins `1.9.8`. | `terraform/versions.tf`, `.github/workflows/terraform-ci.yml` |
| AWS provider | `hashicorp/aws` exactly `5.100.0`. `.terraform.lock.hcl` is committed. | `terraform/versions.tf`, `terraform/.terraform.lock.hcl` |
| Community modules | `terraform-aws-modules/vpc/aws` `5.21.0`; `terraform-aws-modules/eks/aws` `20.37.2`, including its `modules/karpenter` submodule. | `terraform/vpc.tf`, `terraform/eks.tf`, `terraform/karpenter.tf` |
| AWS account | A sandbox account for the human-run plan. Creating the account, state bucket and roles is out of scope. | spec section 5 |
| Operator inputs | Public CIDRs for the API endpoint, and IAM role or user ARNs for cluster admins and KMS administrators. None of these have real defaults. | `terraform/variables.tf` |
| Remote state (optional) | An S3 bucket and KMS key created out of band. Locking with `use_lockfile = true` (Terraform 1.10 or later) or a DynamoDB table. | `terraform/backend.tf` |
| Tests | Go 1.23 or later (the module line in `tests/terratest/go.mod` is `go 1.23.0`). CI currently uses Go 1.22; see the review. | `tests/terratest/go.mod`, `tests/terratest/README.md` |
| Lint and scan | `tflint` with the AWS ruleset `0.44.0`; `checkov` (not version-pinned in CI). | `terraform/.tflint.hcl`, `terraform/.checkov.yaml` |

## Repository layout

Everything Terraform lives in `terraform/`:

| File | Purpose |
|------|---------|
| `versions.tf` | Terraform and provider version constraints |
| `providers.tf` | The only `provider "aws"` block; `offline_plan` switches; default tags |
| `backend.tf` | Commented S3 backend example. Nothing initialises it. |
| `variables.tf` | All inputs, typed and described, with validation |
| `locals.tf` | Names, AZs, tags, discovery tag, IRSA subject map |
| `vpc.tf` | VPC module: subnets, single NAT, default security group lockdown, flow logs |
| `kms.tf` | Customer-managed key for CloudWatch Logs (control plane and flow logs) |
| `eks.tf` | EKS module: cluster, endpoint, secrets key, logging, OIDC, access entries |
| `nodegroups.tf` | The three managed node group definitions |
| `iam.tf` | IRSA roles for VPC CNI and EBS CSI; optional CMK policy for EBS CSI |
| `addons.tf` | Managed add-ons with versions, IRSA wiring, and tolerations |
| `karpenter.tf` | Karpenter submodule: controller IRSA, node role, queue, EventBridge rules |
| `outputs.tf` | Outputs (none are sensitive) |
| `terraform.tfvars.example` | Placeholder values only |
| `.tflint.hcl`, `.checkov.yaml` | Lint configuration and justified checkov skips |

The plan named `node_groups.tf` and `iam_irsa.tf`. The code uses `nodegroups.tf` and `iam.tf` instead (review finding m-2).

## Usage

1. Optional: enable remote state. In `terraform/backend.tf`, uncomment the `backend "s3"` block and fill in your own bucket, key, KMS key and lock settings. Create the bucket and key first, outside this repository. Never commit real values.
2. Create your local inputs. `terraform.tfvars` is git-ignored:

   ```sh
   cd terraform
   cp terraform.tfvars.example terraform.tfvars
   ```

   Replace every `REPLACE-ME` value. Set `public_access_cidrs` to your operator CIDRs.
3. Initialise:

   ```sh
   terraform init                # with the backend configured
   terraform init -backend=false # local checks only
   ```
4. Plan (plan only; this repository never applies):

   ```sh
   terraform plan -out=tfplan
   ```

### Example `terraform.tfvars.example`

This is the file as shipped. Every value is a placeholder: `123456789012` is the AWS documentation account ID, and `203.0.113.10/32` is an RFC 5737 documentation address.

```hcl
# Placeholder values only. Copy to terraform.tfvars and replace every REPLACE-ME value.
# Account IDs below are AWS documentation placeholders (123456789012).

region       = "ap-south-1"
cluster_name = "eks-example"
environment  = "sandbox"
project      = "eks-platform"

# Documentation range (RFC 5737). Replace with your operator CIDRs.
public_access_cidrs = ["203.0.113.10/32"]

cluster_admin_principal_arns = [
  "arn:aws:iam::123456789012:role/REPLACE-ME-cluster-admin",
]

kms_key_administrators = [
  "arn:aws:iam::123456789012:role/REPLACE-ME-kms-admin",
]

tags = {
  Owner = "REPLACE-ME"
}
```

Every other input uses its default. See [variables and outputs](001-variables-outputs.md).

## How to plan

### Static checks (no AWS calls)

Run from `terraform/`:

```sh
terraform fmt -check -recursive
terraform init -backend=false
terraform validate
tflint --init && tflint
checkov -d .
```

Per the review, these pass locally, with one checkov warning: `Unable to load module (terraform-aws-modules/kms/aws)`. CI uses Terraform `1.9.8`, so re-run under that version before relying on the result.

### Plan-only Terratest

```sh
cd tests/terratest
go test -v -timeout 20m ./...
```

The suite only calls `InitAndPlan*` and fake credentials are used. A CI guard fails the build if `Apply` or `Destroy` appears in the tests. **The suite currently fails by design**: every positive test fails at the shared plan step because of B-2, and two negative cases fail because of B-1. See `tests/terratest/README.md` for the full list of known issues.

### Sandbox plan (human-run only)

FR-29 and AC-06 require one plan against a sandbox account, run by a human with operator-supplied credentials. It is separate from the test suite and is never run by Terratest or an agent (NFR-12):

```sh
cd terraform
terraform plan -var-file=terraform.tfvars.example
```

Replace the placeholder values with real sandbox values before running this. Plan only; do not apply.

## Related

- Spec: [specs/001-eks-cluster.md](../specs/001-eks-cluster.md)
- Plan: [plans/001-eks-cluster.md](../plans/001-eks-cluster.md)
- Review: [reviews/001-eks-cluster.md](../reviews/001-eks-cluster.md)
