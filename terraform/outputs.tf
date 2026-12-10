output "cluster_name" {
  description = "EKS cluster name."
  value       = module.eks.cluster_name
}

output "cluster_endpoint" {
  description = "EKS API server endpoint URL."
  value       = module.eks.cluster_endpoint
}

output "cluster_oidc_issuer_url" {
  description = "OIDC issuer URL of the cluster, used in IRSA trust conditions."
  value       = module.eks.cluster_oidc_issuer_url
}

output "oidc_provider_arn" {
  description = "ARN of the IAM OIDC provider for IRSA."
  value       = module.eks.oidc_provider_arn
}

output "node_group_names" {
  description = "Keys of the managed node groups: system, general, spot."
  value       = keys(module.eks.eks_managed_node_groups)
}

output "vpc_id" {
  description = "VPC ID."
  value       = module.vpc.vpc_id
}

output "private_subnet_ids" {
  description = "Private subnet IDs used by nodes and pods."
  value       = module.vpc.private_subnets
}

output "public_subnet_ids" {
  description = "Public subnet IDs used by the NAT gateway and load balancers."
  value       = module.vpc.public_subnets
}

output "karpenter_node_role_name" {
  description = "IAM role name for Karpenter-launched nodes."
  value       = module.karpenter.node_iam_role_name
}

output "karpenter_controller_role_arn" {
  description = "IAM role ARN for the Karpenter controller (IRSA)."
  value       = module.karpenter.iam_role_arn
}

output "karpenter_queue_name" {
  description = "SQS interruption queue name for Karpenter."
  value       = module.karpenter.queue_name
}

output "irsa_subjects" {
  description = "Plan-known map of IRSA role to namespace:serviceaccount subject."
  value       = local.irsa_subjects
}
