---
id: "001-s3"
type: story
status: draft
source: intents/001-eks-cluster.md
approved_by: ""
---
# Story 001-s3: Three managed node groups (system, general, spot)

## User value
As a platform engineer, I want separate system, general and spot managed node groups, so that cluster-critical components are isolated, general workloads autoscale on on-demand capacity, and batch work runs cheaply on spot.

## Acceptance criteria
1. Exactly three managed node groups are planned in the private subnets: `system`, `general`, `spot`.
2. `system`: on-demand, small instance type (variable), carries a taint (e.g. `CriticalAddonsOnly=true:NoSchedule`) and a fixed small size.
3. `general`: on-demand, with `min_size < max_size` and `desired_size` set so it can autoscale; instance types are variable-driven.
4. `spot`: capacity type `SPOT`, at least 2 distinct instance types, labelled `workload=batch`.
5. Every node group uses a launch template that requires IMDSv2 (`http_tokens = required`) with a hop limit of 1 or 2 documented.
6. Every node group's EBS volumes are encrypted (KMS key or AWS-managed, variable-selectable).
7. Node IAM role carries only the minimum managed policies required (worker node, CNI via IRSA preferred, ECR read-only).
8. Node security groups are minimal; no `0.0.0.0/0` ingress.
9. Node groups are tagged for cluster-autoscaler auto-discovery.
10. `terraform fmt -check`, `terraform validate`, `tflint` and `checkov` (no HIGH findings) pass.
11. A plan-only Terratest asserts group count, taint, label, capacity types, IMDSv2 and EBS encryption using `InitAndPlan*` only.

## Dependencies
- 001-s1 (private subnets), 001-s2 (cluster).

## Out of scope
- Deploying cluster-autoscaler or Karpenter itself (IAM prep is in 001-s4).
- Workload scheduling, pod disruption or node-image upgrade strategy.
- Custom AMIs.
