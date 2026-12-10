locals {
  node_group_base = {
    ami_type                   = "AL2023_x86_64_STANDARD"
    use_custom_launch_template = true
    enable_monitoring          = true

    iam_role_attach_cni_policy   = false
    iam_role_additional_policies = {}

    metadata_options = {
      http_endpoint               = "enabled"
      http_tokens                 = "required"
      http_put_response_hop_limit = var.imds_hop_limit
    }

    block_device_mappings = {
      xvda = {
        device_name = "/dev/xvda"
        ebs = {
          volume_size           = var.node_disk_size_gb
          volume_type           = "gp3"
          encrypted             = true
          kms_key_id            = var.node_ebs_kms_key_arn
          delete_on_termination = true
        }
      }
    }
  }

  eks_managed_node_groups = {
    system = merge(local.node_group_base, {
      capacity_type  = "ON_DEMAND"
      instance_types = var.system_instance_types
      min_size       = var.system_size.min
      max_size       = var.system_size.max
      desired_size   = var.system_size.desired
      labels         = { workload = "system" }
      taints = {
        critical = {
          key    = "CriticalAddonsOnly"
          value  = "true"
          effect = "NO_SCHEDULE"
        }
      }
    })

    general = merge(local.node_group_base, {
      capacity_type  = "ON_DEMAND"
      instance_types = var.general_instance_types
      min_size       = var.general_scaling.min
      max_size       = var.general_scaling.max
      desired_size   = var.general_scaling.desired
      labels         = { workload = "general" }
    })

    spot = merge(local.node_group_base, {
      capacity_type  = "SPOT"
      instance_types = var.spot_instance_types
      min_size       = var.spot_scaling.min
      max_size       = var.spot_scaling.max
      desired_size   = var.spot_scaling.desired
      labels         = { workload = "batch" }
    })
  }
}
