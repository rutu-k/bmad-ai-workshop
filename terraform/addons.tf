locals {
  system_toleration = {
    key      = "CriticalAddonsOnly"
    operator = "Exists"
    effect   = "NoSchedule"
  }

  cluster_addons = {
    vpc-cni = {
      addon_version               = var.addon_versions.vpc_cni
      before_compute              = true
      service_account_role_arn    = aws_iam_role.vpc_cni.arn
      resolve_conflicts_on_create = "OVERWRITE"
      resolve_conflicts_on_update = "OVERWRITE"
    }

    kube-proxy = {
      addon_version               = var.addon_versions.kube_proxy
      before_compute              = true
      resolve_conflicts_on_create = "OVERWRITE"
      resolve_conflicts_on_update = "OVERWRITE"
    }

    coredns = {
      addon_version               = var.addon_versions.coredns
      resolve_conflicts_on_create = "OVERWRITE"
      resolve_conflicts_on_update = "OVERWRITE"
      configuration_values        = jsonencode({ tolerations = [local.system_toleration] })
    }

    aws-ebs-csi-driver = {
      addon_version               = var.addon_versions.ebs_csi
      service_account_role_arn    = aws_iam_role.ebs_csi.arn
      resolve_conflicts_on_create = "OVERWRITE"
      resolve_conflicts_on_update = "OVERWRITE"
      configuration_values        = jsonencode({ controller = { tolerations = [local.system_toleration] } })
    }
  }
}
