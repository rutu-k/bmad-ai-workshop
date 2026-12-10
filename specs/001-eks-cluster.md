---
id: "001"
type: spec
status: draft
source: intents/001-eks-cluster.md
approved_by: ""
---
# Spec 001: Production-style EKS cluster via Terraform

Sources: `intents/001-eks-cluster.md` (approved); `stories/001-s1-network.md`, `001-s2-control-plane.md`, `001-s3-node-groups.md`, `001-s4-iam-irsa-addons.md`, `001-s5-hardening-and-verification.md` (all draft).

## 1. Analysis (Mary)

### 1.1 Assumptions
- A1. Single region per deployment, `ap-south-1` default, 3 AZs derived from the region.
- A2. Kubernetes 1.31 default; add-on versions are compatible with it.
- A3. Verification is plan-only. Nothing is applied; tests use fake credentials and never touch real AWS.
- A4. Remote state backend is documented only, never initialised.
- A5. Real public-endpoint CIDRs are supplied by operators outside this repo.

### 1.2 Risks
| ID | Risk | Mitigation (as requirement) |
|----|------|------------------------------|
| R1 | Single NAT gateway is an AZ single point of failure for private egress | Accepted for cost; documented (NFR-07) |
| R2 | Public API endpoint exposed too widely | No `0.0.0.0/0` default, CIDRs required (FR-07) |
| R3 | Pinned module/provider versions drift or conflict with K8s 1.31 | Exact pins, committed lock file (NFR-01, NFR-02) |
| R4 | Spot interruptions affect batch workloads | Spot group isolated by label `workload=batch` (FR-17) |
| R5 | Over-broad IAM / checkov skips hide gaps | Least-privilege requirements, justified skips (NFR-04, NFR-10) |
| R6 | Stories assume cluster-autoscaler; Karpenter-ready changes their wording | Decisions D2, D7, D9 |
| R7 | Sandbox plan needs real AWS credentials, but tests must never touch real AWS | Sandbox plan is a separate, human-run check, never part of Terratest (FR-27, NFR-12) |

### 1.3 Cost drivers
- EKS control plane (fixed hourly fee).
- 1 NAT gateway (hourly plus data processing). Per-AZ NAT is excluded.
- SQS interruption queue and EventBridge rules for Karpenter (low, usage-based).
- Node capacity: small on-demand `system`, autoscaling on-demand `general`, spot `batch`. Instance types and sizes are variables.
- KMS CMK(s) for secrets, logs and flow logs.
- CloudWatch Logs ingestion and storage (control-plane and VPC flow logs), 30-day retention.
- EBS volumes (AWS-managed key, no key cost by default).

### 1.4 Security and compliance requirements (summary)
Private-subnet nodes; private plus restricted public endpoint; KMS secrets encryption with rotation; control-plane and flow logging with retention and encryption; IMDSv2 required; encrypted EBS; IRSA with `sub`/`aud`-scoped trust; no wildcard IAM; minimal security groups; no secrets or account IDs in code. Details are in the NFRs below.

### 1.5 Decisions resolved with the user
| ID | Question | Decision |
|----|----------|----------|
| D1 | NAT gateway count | Single NAT gateway |
| D2 | Autoscaler vs Karpenter | Karpenter-ready (no cluster-autoscaler role); includes controller IRSA role, Karpenter node role and interruption queue (D9) |
| D3 | VPC flow logs | Included (KMS-encrypted log group, retention) |
| D4 | Node EBS key | AWS-managed default; customer-managed KMS selectable by variable |
| D5 | Sandbox `terraform plan` | In scope, per intent; run as a separate human-run check with operator-supplied sandbox credentials, never inside Terratest |
| D6 | Log retention | 30 days default (variable) |
| D7 | Autoscaler discovery tags (s3 AC9) | Replaced by `karpenter.sh/discovery` tags |
| D8 | Public endpoint | Enabled, CIDR variable required, no default |
| D9 | Karpenter-ready scope | Controller IRSA role, node IAM role for Karpenter-launched nodes, SQS interruption queue with EventBridge rules, discovery tags |

### 1.6 Open questions
None outstanding. OQ-1 (Karpenter scope) and OQ-2 (sandbox plan) were resolved by D9 and D5.

## 2. Requirements (John)

### 2.1 Functional requirements
Network
- FR-01. The configuration creates one VPC using `terraform-aws-modules/vpc/aws` pinned to an exact version.
- FR-02. The plan contains exactly 3 public and 3 private subnets, one per AZ, across 3 distinct AZs derived from the region variable (default `ap-south-1`).
- FR-03. The plan contains exactly one NAT gateway; all private subnets route outbound traffic through it.
- FR-04. Public subnets carry `kubernetes.io/role/elb=1`; private subnets carry `kubernetes.io/role/internal-elb=1`; all subnets carry `kubernetes.io/cluster/<name>`.
- FR-05. An S3 backend block with state locking is documented (commented or example file) and is never initialised or applied.

Control plane
- FR-06. An EKS cluster is planned via `terraform-aws-modules/eks/aws` pinned to an exact version, in the private subnets. Kubernetes version is a variable defaulting to `1.31`.
- FR-07. Private endpoint access is enabled. Public endpoint access is enabled with `public_access_cidrs` supplied by a required variable with no default and rejecting `0.0.0.0/0` unless explicitly provided.
- FR-08. A customer-managed KMS key with rotation enabled encrypts Kubernetes secrets.
- FR-09. Control-plane logging enables `api`, `audit`, `authenticator`, `controllerManager`, `scheduler`. The log group has retention (variable, default 30 days) and is KMS-encrypted.

Node groups
- FR-10. Exactly three managed node groups exist in the private subnets: `system`, `general`, `spot`.
- FR-11. `system` is on-demand, uses a small variable-driven instance type, has a fixed small size, and carries taint `CriticalAddonsOnly=true:NoSchedule`.
- FR-12. `general` is on-demand with `min_size < max_size` and `desired_size` set; instance types are variable-driven.
- FR-13. `spot` uses capacity type `SPOT`, at least 2 distinct instance types, and label `workload=batch`.
- FR-14. Every node group uses a launch template with `http_tokens = required`; the hop limit (1 or 2) is documented.
- FR-15. Every node group's EBS volumes are encrypted; default is the AWS-managed key, with a variable to select a customer-managed KMS key.
- FR-16. Node subnets and node security group carry `karpenter.sh/discovery=<cluster name>` tags.

IAM, OIDC, add-ons
- FR-17. An IAM OIDC provider for the cluster is planned.
- FR-18. IRSA roles exist for VPC CNI, EBS CSI driver and the Karpenter controller. Each trust policy is scoped to a specific namespace and service account via `sub` and `aud` conditions.
- FR-19. Managed add-ons `vpc-cni`, `coredns`, `kube-proxy`, `aws-ebs-csi-driver` are planned with versions pinned via variables (defaults compatible with K8s 1.31).
- FR-20. `vpc-cni` and `aws-ebs-csi-driver` reference their IRSA role ARNs.
- FR-21. `coredns` and EBS CSI can schedule onto the `system` nodes (tolerations for the system taint) and are ordered after node group creation.
- FR-22. The node IAM role carries only: worker node policy and ECR read-only (CNI permissions come via IRSA).

Karpenter prerequisites
- FR-27. A least-privilege IAM role and instance profile for Karpenter-launched nodes is planned (worker node, CNI-via-IRSA-compatible, ECR read-only, no wildcard) and registered for cluster access.
- FR-28. An SQS interruption queue (KMS-encrypted or SQS-managed encryption, with a queue policy limited to EventBridge) and EventBridge rules for spot interruption, rebalance, instance state change and scheduled health events are planned, with the controller role permitted only the queue actions it needs.

Sandbox verification
- FR-29. `terraform.tfvars.example` lets `terraform plan` succeed in a sandbox account. This check is run by a human with operator-supplied credentials, separately from the test suite, and never applies.

Observability of network and outputs
- FR-23. VPC flow logs are planned to a KMS-encrypted CloudWatch log group with retention (variable, default 30 days).
- FR-24. Root module outputs include cluster name, endpoint, OIDC issuer and node group names; no sensitive values.
- FR-25. A `terraform.tfvars.example` with placeholder values only is provided.
- FR-26. Documentation covers how to run the checks, the backend setup (documented, not applied) and the "no apply" policy.

### 2.2 Non-functional requirements
- NFR-01. `required_version >= 1.9`, AWS provider `~> 5.x` pinned in `versions.tf`.
- NFR-02. Provider and module versions are exact; the lock file is committed.
- NFR-03. No secrets or account IDs in code; ARNs and policies use data sources.
- NFR-04. IAM is least-privilege: no `*` actions on `*` resources in any role or policy.
- NFR-05. Security groups are minimal; no `0.0.0.0/0` ingress except the variable-driven public endpoint CIDRs on the cluster API.
- NFR-06. All variables have types and descriptions, and validation where bounded (e.g. K8s version format, AZ count of 3).
- NFR-07. The single-NAT availability trade-off is documented.
- NFR-08. `terraform fmt -check`, `terraform validate`, `tflint` and `checkov` pass with no HIGH findings.
- NFR-09. Go Terratest suite is plan-only: `InitAndPlan*` only, never `Apply*`/`Destroy*`, fake credentials, no real AWS.
- NFR-10. Any `checkov` skip is listed with a written justification.
- NFR-11. Nothing in the repo or its tests runs `terraform apply`.
- NFR-12. Sandbox plan credentials are never stored in the repo or used by Terratest or any agent.

## 3. Traceability (story -> requirement)

| Story | Requirements |
|-------|--------------|
| 001-s1 Network | FR-01, FR-02, FR-03, FR-04, FR-05, FR-25, NFR-01, NFR-03, NFR-07, NFR-08, NFR-09 |
| 001-s2 Control plane | FR-06, FR-07, FR-08, FR-09, NFR-03, NFR-04, NFR-05, NFR-08, NFR-09 |
| 001-s3 Node groups | FR-10, FR-11, FR-12, FR-13, FR-14, FR-15, FR-16, FR-22, FR-27, NFR-05, NFR-08, NFR-09 |
| 001-s4 OIDC, IRSA, add-ons | FR-17, FR-18, FR-19, FR-20, FR-21, FR-28, NFR-03, NFR-04, NFR-08, NFR-09 |
| 001-s5 Hardening and verification | FR-23, FR-24, FR-25, FR-26, FR-29, NFR-02, NFR-04, NFR-05, NFR-06, NFR-08, NFR-09, NFR-10, NFR-11, NFR-12 |

Deviations from story text: s1 AC4 ("at least one NAT") tightened to exactly one (D1); s3 AC9 and s4 AC2 autoscaler wording replaced per D2/D7; s3 AC6 default fixed per D4; s5 AC3 flow logs mandatory per D3; s3/s4 gain Karpenter node role and interruption queue (D9); s5 AC4 sandbox plan is kept, with the human-run constraint added (D5). No deviation from the intent. The stories should be updated by their owning stage.

## 4. Acceptance criteria

- AC-01. `terraform fmt -check`, `terraform validate`, `tflint` and `checkov` (no HIGH) pass on the full configuration. (NFR-08)
- AC-02. Plan-only Terratest passes using only `InitAndPlan*` with fake credentials, and asserts:
  - 3 public and 3 private subnets across 3 AZs, one NAT gateway, ELB discovery tags (FR-02..04);
  - K8s version, endpoint settings, secrets encryption config, enabled log types, log retention (FR-06..09);
  - 3 node groups with taint, label, capacity types, IMDSv2, EBS encryption, Karpenter discovery tags (FR-10..16);
  - OIDC provider, three IRSA roles' `sub`/`aud` conditions, four add-ons (FR-17..20);
  - flow logs with encrypted log group (FR-23);
  - Karpenter node role and interruption queue with EventBridge rules (FR-27, FR-28).
- AC-03. Static inspection confirms exact version pins, committed lock file, no hardcoded secrets or account IDs, no `0.0.0.0/0` default, no wildcard IAM. (NFR-01..05)
- AC-04. `terraform.tfvars.example` has placeholders only; outputs contain no sensitive values; docs cover checks, backend and no-apply policy. (FR-24..26)
- AC-05. Any `checkov` skips appear with written justification. (NFR-10)
- AC-06. Human-run `terraform plan` with `terraform.tfvars.example` succeeds in the sandbox account, without apply. (FR-29, NFR-12)

## 5. Out of scope
- `terraform apply`, `destroy`, workload deployment, CI/CD for apps.
- Per-AZ NAT gateways, VPC endpoints, Transit Gateway, peering.
- Installing Karpenter or cluster-autoscaler controllers/Helm charts; cluster-autoscaler IAM role.
- Additional add-ons (metrics-server, ALB controller), custom AMIs, node upgrade strategy.
- Application IAM roles, observability stack (Prometheus, Grafana, alerting).
- Real public-endpoint CIDR values; creating the state bucket/lock table.
