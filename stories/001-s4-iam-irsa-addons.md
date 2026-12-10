---
id: "001-s4"
type: story
status: draft
source: intents/001-eks-cluster.md
approved_by: ""
---
# Story 001-s4: OIDC provider, IRSA roles and core add-ons

## User value
As a platform engineer, I want an OIDC provider, least-privilege IRSA roles and the core managed add-ons, so that cluster components get AWS permissions without node-wide credentials and the cluster has working networking, DNS and storage.

## Acceptance criteria
1. An IAM OIDC provider for the cluster is planned.
2. IRSA roles exist for VPC CNI, EBS CSI driver and cluster-autoscaler (or Karpenter-ready equivalent, choice documented); each trust policy is scoped to the specific namespace and service account via `sub` and `aud` conditions.
3. Each IRSA role attaches only the minimum permissions needed; no `*` actions on `*` resources.
4. Managed add-ons `vpc-cni`, `coredns`, `kube-proxy` and `aws-ebs-csi-driver` are planned with versions pinned via variables (default compatible with Kubernetes 1.31).
5. `vpc-cni` and `aws-ebs-csi-driver` add-ons reference their IRSA role ARNs.
6. Add-on ordering is correct: `coredns` and EBS CSI are scheduled onto nodes from 001-s3 (tolerations for the system taint where needed).
7. No secrets or account IDs are hardcoded; ARNs are built from data sources.
8. `terraform fmt -check`, `terraform validate`, `tflint` and `checkov` (no HIGH findings) pass.
9. A plan-only Terratest asserts the OIDC provider, the three IRSA roles' trust conditions and the four add-ons using `InitAndPlan*` only.

## Dependencies
- 001-s2 (cluster, OIDC issuer) and 001-s3 (nodes for add-on scheduling).

## Out of scope
- Installing cluster-autoscaler or Karpenter controllers/Helm charts.
- Additional add-ons (e.g. metrics-server, ALB controller).
- Pod-level workloads or application IAM roles.
