data "aws_partition" "current" {}

data "aws_caller_identity" "current" {}

locals {
  name = var.cluster_name

  azs = var.azs != null ? var.azs : [for s in ["a", "b", "c"] : "${var.region}${s}"]

  tags = merge(
    {
      Project     = var.project
      Environment = var.environment
      ManagedBy   = "terraform"
      Spec        = "001"
    },
    var.tags,
  )

  cluster_tag_key = "kubernetes.io/cluster/${local.name}"
  discovery_tag   = { "karpenter.sh/discovery" = local.name }

  oidc_issuer = replace(module.eks.cluster_oidc_issuer_url, "https://", "")

  irsa_subjects = {
    vpc_cni              = "kube-system:aws-node"
    ebs_csi              = "kube-system:ebs-csi-controller-sa"
    karpenter_controller = "karpenter:karpenter"
  }
}
