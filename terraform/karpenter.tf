module "karpenter" {
  #checkov:skip=CKV_AWS_356:Karpenter v1 controller policy needs Resource "*" for ec2:Describe* and pricing:GetProducts, which have no resource-level scope; launch and terminate are tag-scoped and PassRole is limited to the node role (plan K-4)
  source  = "terraform-aws-modules/eks/aws//modules/karpenter"
  version = "20.37.2"

  cluster_name = module.eks.cluster_name

  enable_v1_permissions           = true
  enable_irsa                     = true
  irsa_oidc_provider_arn          = module.eks.oidc_provider_arn
  irsa_namespace_service_accounts = [local.irsa_subjects.karpenter_controller]
  enable_pod_identity             = false

  create_node_iam_role              = true
  node_iam_role_attach_cni_policy   = false
  node_iam_role_additional_policies = {}
  create_instance_profile           = true

  create_access_entry = true

  enable_spot_termination   = true
  queue_name                = local.name
  queue_managed_sse_enabled = true
}
