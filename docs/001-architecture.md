---
id: "001"
type: docs
status: draft
source: "terraform/ (vpc.tf, eks.tf, nodegroups.tf, addons.tf, iam.tf, kms.tf, karpenter.tf, outputs.tf, locals.tf); plans/001-eks-cluster.md sections 2-5; reviews/001-eks-cluster.md"
approved_by: ""
---
# Architecture: VPC, EKS, node groups and IAM

Describes the resources in the Terraform code as written. Values come from `terraform/`; where the plan or spec differs, that is noted. Default values are shown. Every one is a variable.

## Diagram

```mermaid
flowchart TB
  subgraph REGION["AWS region (default ap-south-1)"]
    subgraph VPC["VPC 10.0.0.0/16 (vpc module 5.21.0)"]
      IGW["Internet gateway"]
      subgraph PUB["Public subnets x3: 10.0.100.0/24, 10.0.101.0/24, 10.0.102.0/24"]
        NAT["Single NAT gateway, in the first public subnet"]
      end
      subgraph PRIV["Private subnets x3: 10.0.0.0/20, 10.0.16.0/20, 10.0.32.0/20"]
        SYS["system node group: t3.medium, 2 on-demand, taint CriticalAddonsOnly"]
        GEN["general node group: m6i.large, 1/2/4 on-demand"]
        SPOT["spot node group: m6i.large, m5.large, m5a.large, 0/1/5, label workload=batch"]
      end
      FLOW["VPC flow logs (ALL traffic)"]
    end
    EKS["EKS control plane (cluster_version 1.35 by default). Private endpoint plus public endpoint restricted to public_access_cidrs."]
    KMSS[("KMS CMK: Kubernetes secrets, rotation on")]
    KMSL[("KMS CMK: CloudWatch Logs, rotation on")]
    CWL["CloudWatch log groups: control plane (5 log types) and flow logs, 30-day retention"]
    subgraph IAMG["IAM"]
      OIDC["IAM OIDC provider"]
      IRSA_CNI["IRSA role: vpc-cni (kube-system:aws-node)"]
      IRSA_EBS["IRSA role: ebs-csi (kube-system:ebs-csi-controller-sa)"]
      IRSA_KARP["IRSA role: Karpenter controller (karpenter:karpenter)"]
      NODE_MNG["Node roles x3: WorkerNode + ECR read-only"]
      NODE_KARP["Karpenter node role and instance profile"]
    end
    SQS["SQS interruption queue (SSE-SQS)"]
    EB["EventBridge rules x4: health, spot interruption, rebalance, state change"]
  end

  IGW --> NAT
  PRIV -- "0.0.0.0/0" --> NAT
  EKS --> PRIV
  SYS --> EKS
  GEN --> EKS
  SPOT --> EKS
  KMSS -. "encrypts secrets" .-> EKS
  KMSL -. "encrypts logs" .-> CWL
  EKS --> CWL
  FLOW --> CWL
  OIDC --> IRSA_CNI
  OIDC --> IRSA_EBS
  OIDC --> IRSA_KARP
  EB --> SQS
  SQS --> IRSA_KARP
  NODE_KARP -. "used by Karpenter-launched nodes" .-> EKS
```

Karpenter is not installed. The controller IRSA role, node role, queue and rules exist, but no Karpenter pods run.

## Network

| Item | Value | Code |
|------|-------|------|
| Region | `ap-south-1` | `variables.tf` `region` |
| AZs | `ap-south-1a`, `ap-south-1b`, `ap-south-1c`, derived from the region when `azs` is null | `locals.tf` `azs` |
| VPC CIDR | `10.0.0.0/16` (prefix must be /16 to /24) | `variables.tf` `vpc_cidr` |
| Private subnets (nodes and pods) | `10.0.0.0/20`, `10.0.16.0/20`, `10.0.32.0/20`, one per AZ | `private_subnet_cidrs` |
| Public subnets (NAT and load balancers) | `10.0.100.0/24`, `10.0.101.0/24`, `10.0.102.0/24`, one per AZ | `public_subnet_cidrs` |
| NAT | `single_nat_gateway = true`. One NAT gateway for all private subnets, so the private route tables all use it. | `vpc.tf` |
| DNS | Hostnames and support enabled | `vpc.tf` |
| Default security group | Managed with no ingress and no egress rules | `vpc.tf` |
| Flow logs | ALL traffic, to a CloudWatch log group encrypted with the logs CMK, retention `log_retention_days` (30) | `vpc.tf` |
| Subnet tags | Public: `kubernetes.io/role/elb=1`. Private: `kubernetes.io/role/internal-elb=1`. Both: `kubernetes.io/cluster/<name>=shared`. Private subnets and the node security group also carry `karpenter.sh/discovery=<name>`. | `vpc.tf`, `eks.tf` |

The single NAT gateway is a known availability trade-off (R1). If its AZ fails, every private subnet loses outbound access. The docs stage records this in the [security and cost](001-security-and-cost.md) document. Validation checks that subnet prefix lengths are valid. It does **not** yet check that subnets fall inside `vpc_cidr` or do not overlap (review finding M-3). A subnet outside the VPC would pass plan and fail at apply.

## EKS control plane

| Item | Value | Code |
|------|-------|------|
| Name | `cluster_name` (also prefixes IAM role names and the queue name) | `locals.tf` `name` |
| Kubernetes version | `kubernetes_version`, default `1.35`. The spec and plan say `1.31` (B-1). | `variables.tf` |
| Placement | Control plane and nodes in private subnets | `eks.tf` |
| Endpoint | Private access on. Public access on, limited to `public_access_cidrs`. | `eks.tf` |
| Secrets encryption | Customer-managed key from the EKS module, rotation on, `secrets` resource | `eks.tf` |
| Control-plane logs | `api`, `audit`, `authenticator`, `controllerManager`, `scheduler`. Log group retention `log_retention_days`, encrypted with the logs CMK. | `eks.tf` |
| OIDC | IRSA enabled; the IAM OIDC provider is created by the module | `eks.tf` |
| Authentication | `authentication_mode = "API"`. No `aws-auth` ConfigMap and no kubernetes or helm provider. | `eks.tf` (ADR-05) |
| Admin access | One access entry per `cluster_admin_principal_arns`, with `AmazonEKSClusterAdminPolicy` at cluster scope. The cluster creator gets no automatic admin rights. | `eks.tf` |
| Self-managed add-ons | Not bootstrapped (`bootstrap_self_managed_addons = false`). Managed add-ons provide CNI, kube-proxy and CoreDNS. | `eks.tf` |

## Node groups

All three are EKS managed node groups in private subnets. They share these settings (`nodegroups.tf`):

- AMI type `AL2023_x86_64_STANDARD`. No AMI release version is pinned, so the AMI for a given Kubernetes version is whichever EKS currently returns.
- Launch template with IMDSv2 required (`http_tokens = required`), hop limit `imds_hop_limit` (default 1). Hop limit 1 means pods cannot reach IMDS, so all pod AWS access goes through IRSA.
- Root volume: `gp3`, `node_disk_size_gb` (default 50), encrypted. Uses the AWS-managed `aws/ebs` key unless `node_ebs_kms_key_arn` is set.
- Detailed monitoring on. No SSH key and no remote access.
- Each group gets its own IAM role with exactly `AmazonEKSWorkerNodePolicy` and `AmazonEC2ContainerRegistryReadOnly`. The CNI policy is not attached to the node role (it comes via IRSA).

| Group | Capacity | Instance types (default) | min / desired / max | Label | Taint |
|-------|----------|--------------------------|---------------------|-------|-------|
| `system` | ON_DEMAND | `t3.medium` | 2 / 2 / 2 | `workload=system` | `CriticalAddonsOnly=true:NoSchedule` |
| `general` | ON_DEMAND | `m6i.large` | 1 / 2 / 4 | `workload=general` | none |
| `spot` | SPOT | `m6i.large`, `m5.large`, `m5a.large` | 0 / 1 / 5 | `workload=batch` | none |

- Batch workloads are isolated from others only by the label. Nothing taints the spot group, so a pod without a `nodeSelector` can land on spot capacity (plan K-5, accepted for now).
- `desired_size` changes after creation are ignored by Terraform. The pinned EKS module sets `ignore_changes` on `scaling_config[0].desired_size` (verified in the module source). See the [runbook](001-runbook.md#scale-node-groups).
- Karpenter-ready: the `system` group is where the controller will run, since it tolerates the system taint. No cluster-autoscaler tags or role exist.

## Managed add-ons and IRSA

| Add-on | Version variable | Ordering | IRSA role | Tolerations | Conflict resolution |
|--------|------------------|----------|-----------|-------------|---------------------|
| `vpc-cni` | `addon_versions.vpc_cni` | before compute | `<name>-vpc-cni`, subject `kube-system:aws-node` | none | `OVERWRITE` |
| `kube-proxy` | `addon_versions.kube_proxy` | before compute | none | none | `OVERWRITE` |
| `coredns` | `addon_versions.coredns` | after node groups | none | `CriticalAddonsOnly` (controller) | `OVERWRITE` |
| `aws-ebs-csi-driver` | `addon_versions.ebs_csi` | after node groups | `<name>-ebs-csi`, subject `kube-system:ebs-csi-controller-sa` | controller only | `OVERWRITE` |

The `before_compute` ordering means the CNI and kube-proxy exist before nodes start. CoreDNS and EBS CSI wait for nodes. The EBS CSI node DaemonSet has no tolerations set in the code, so whether EBS volumes can mount on system nodes is unverified (review finding M-4). `OVERWRITE` can replace manual changes to these add-ons (m-7).

## IAM

| Role | Created by | Trusted by | Attached permissions | Notes |
|------|-----------|------------|----------------------|-------|
| `<name>-vpc-cni` | `iam.tf` | OIDC, `sub` `kube-system:aws-node`, `aud` `sts.amazonaws.com` | AWS managed `AmazonEKS_CNI_Policy` | Trust uses `StringEquals`, no wildcards |
| `<name>-ebs-csi` | `iam.tf` | OIDC, `sub` `kube-system:ebs-csi-controller-sa`, `aud` `sts.amazonaws.com` | AWS managed `AmazonEBSCSIDriverPolicy`. When `node_ebs_kms_key_arn` is set, an inline policy adds `kms:CreateGrant`, `Encrypt`, `Decrypt`, `ReEncrypt*`, `GenerateDataKey*`, `DescribeKey` on that key only. | This is the only role that gets CMK permissions (see open question below) |
| `<name>-karpenter-controller` | `karpenter.tf` (module) | OIDC, `karpenter:karpenter` | Module v1 controller policy: tag-scoped EC2 launch and terminate, `iam:PassRole` only on the node role, SQS actions only on the interruption queue, `eks:DescribeCluster` on this cluster | Read-only `ec2:Describe*` and `pricing:GetProducts` use `Resource: *`, with a checkov skip |
| Karpenter node role and instance profile | `karpenter.tf` (module) | EC2 | `AmazonEKSWorkerNodePolicy`, `AmazonEC2ContainerRegistryReadOnly` only | Access entry created for this role. The CNI policy and extra policies are switched off. |
| Managed node group roles (x3) | `eks.tf` (module) | EC2 | `AmazonEKSWorkerNodePolicy`, `AmazonEC2ContainerRegistryReadOnly` | Per group |
| EKS cluster role | `eks.tf` (module) | EKS | Module defaults (`AmazonEKSClusterPolicy`, `AmazonEKSVPCResourceController`) | Accepted in the plan |
| Flow log role | `vpc.tf` (module) | VPC flow logs | Module default: CloudWatch Logs actions on the flow log group | Verify no `*` resource (plan T-05) |

Open question: when `node_ebs_kms_key_arn` is set, the code grants the CMK to the EBS CSI role only. It adds nothing to the node group roles, and the plan's K-9 risk notes that a CMK for EBS needs grants for the node role too. This has not been verified against a plan or apply.

## Encryption keys

| Key | Created by | Rotation | Deletion window | Used for |
|-----|-----------|----------|-----------------|----------|
| Secrets CMK | EKS module (`create_kms_key = true`) | on | module default | Kubernetes secrets envelope encryption. Administrators from `kms_key_administrators`. |
| Logs CMK | `kms.tf` (`aws_kms_key.logs`) | on | 30 days | Control-plane log group and VPC flow log group. Policy: account root administration, and the CloudWatch Logs service constrained by `kms:EncryptionContext:aws:logs:arn` to log groups in this account and region. |
| Node EBS | AWS-managed `aws/ebs` by default | n/a | n/a | Node root volumes. A customer-managed key is used when `node_ebs_kms_key_arn` is set. |

## Karpenter prerequisites

Created by `karpenter.tf` through the pinned `modules/karpenter` submodule with `enable_spot_termination = true` and `enable_v1_permissions = true`:

- SQS interruption queue named after the cluster, with SSE-SQS encryption, a 5-minute message retention, and a policy that allows only EventBridge and SQS to send to it (per the module).
- Four EventBridge rules that send to the queue (confirmed in the module source): `AWS Health Event`, `EC2 Spot Instance Interruption Warning`, `EC2 Instance Rebalance Recommendation` and `EC2 Instance State-change Notification`.
- Controller IRSA role, node role and instance profile (see the IAM table).

The Karpenter Helm chart, `NodePool` and `EC2NodeClass` are out of scope. Controller version compatibility with these IAM permissions is a documented risk (plan K-11).

## Outputs

Twelve outputs, none sensitive. See [variables and outputs](001-variables-outputs.md#outputs). `cluster_certificate_authority_data` is deliberately not exposed (FR-24).
