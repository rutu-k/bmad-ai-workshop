module "eks" {
  #checkov:skip=CKV_AWS_38:public endpoint is intentional and restricted by public_access_cidrs (required; 0.0.0.0/0 needs explicit opt-in), ADR-03
  #checkov:skip=CKV_AWS_39:public endpoint is enabled on purpose and restricted by CIDR, ADR-03 and D8
  #checkov:skip=CKV_AWS_58:secrets envelope encryption is set via create_kms_key and cluster_encryption_config; module renders it in a dynamic block checkov cannot resolve
  #checkov:skip=CKV_AWS_111:module IPv6 CNI policy is gated by create_cni_ipv6_iam_policy (default false) and not attached on this IPv4 cluster
  #checkov:skip=CKV_AWS_356:module IPv6 CNI policy is gated by create_cni_ipv6_iam_policy (default false) and not attached on this IPv4 cluster
  source  = "terraform-aws-modules/eks/aws"
  version = "20.37.2"

  cluster_name    = local.name
  cluster_version = var.kubernetes_version

  vpc_id                   = module.vpc.vpc_id
  subnet_ids               = module.vpc.private_subnets
  control_plane_subnet_ids = module.vpc.private_subnets

  cluster_endpoint_private_access      = true
  cluster_endpoint_public_access       = true
  cluster_endpoint_public_access_cidrs = var.public_access_cidrs

  create_kms_key                = true
  kms_key_enable_default_policy = true
  kms_key_administrators        = var.kms_key_administrators
  enable_kms_key_rotation       = true
  cluster_encryption_config = {
    resources = ["secrets"]
  }

  cluster_enabled_log_types              = ["api", "audit", "authenticator", "controllerManager", "scheduler"]
  create_cloudwatch_log_group            = true
  cloudwatch_log_group_retention_in_days = var.log_retention_days
  cloudwatch_log_group_kms_key_id        = aws_kms_key.logs.arn

  enable_irsa = true

  authentication_mode                      = "API"
  enable_cluster_creator_admin_permissions = false
  access_entries = { for arn in var.cluster_admin_principal_arns : arn => {
    principal_arn = arn
    policy_associations = {
      admin = {
        policy_arn   = "arn:${data.aws_partition.current.partition}:eks::aws:cluster-access-policy/AmazonEKSClusterAdminPolicy"
        access_scope = { type = "cluster" }
      }
    }
  } }

  bootstrap_self_managed_addons = false
  cluster_addons                = local.cluster_addons

  eks_managed_node_groups  = local.eks_managed_node_groups
  node_security_group_tags = local.discovery_tag
}
