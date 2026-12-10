variable "region" {
  description = "AWS region for every resource in this root module."
  type        = string
  default     = "ap-south-1"

  validation {
    condition     = can(regex("^[a-z]{2}(-[a-z]+)+-[0-9]$", var.region))
    error_message = "region must be an AWS region name such as ap-south-1."
  }
}

variable "azs" {
  description = "Exactly three distinct availability zones in var.region. Null derives <region>a, <region>b, <region>c."
  type        = list(string)
  default     = null

  validation {
    condition = var.azs == null || (
      length(var.azs) == 3 &&
      length(distinct(var.azs)) == 3 &&
      alltrue([for az in var.azs : startswith(az, var.region)])
    )
    error_message = "azs must be null or three distinct zones, each starting with var.region."
  }
}

variable "cluster_name" {
  description = "EKS cluster name. Also prefixes IAM role names, so it is kept short."
  type        = string

  validation {
    condition     = can(regex("^[a-zA-Z][a-zA-Z0-9-]{0,37}$", var.cluster_name))
    error_message = "cluster_name must start with a letter, use letters, digits or hyphens, and be at most 38 characters."
  }
}

variable "kubernetes_version" {
  description = "EKS Kubernetes minor version, for example 1.35."
  type        = string
  default     = "1.35"

  validation {
    condition     = can(regex("^1\\.[0-9]{2}$", var.kubernetes_version))
    error_message = "kubernetes_version must look like 1.35."
  }
}

variable "project" {
  description = "Value of the Project tag applied to every resource."
  type        = string
  default     = "eks-platform"

  validation {
    condition     = length(var.project) > 0 && length(var.project) <= 128
    error_message = "project must be 1 to 128 characters."
  }
}

variable "environment" {
  description = "Value of the Environment tag applied to every resource."
  type        = string
  default     = "sandbox"

  validation {
    condition     = contains(["sandbox", "dev", "staging", "prod"], var.environment)
    error_message = "environment must be one of sandbox, dev, staging, prod."
  }
}

variable "tags" {
  description = "Extra tags merged into the provider default_tags."
  type        = map(string)
  default     = {}
}

variable "vpc_cidr" {
  description = "IPv4 CIDR block of the VPC."
  type        = string
  default     = "10.0.0.0/16"

  validation {
    condition     = can(cidrnetmask(var.vpc_cidr)) && tonumber(split("/", var.vpc_cidr)[1]) >= 16 && tonumber(split("/", var.vpc_cidr)[1]) <= 24
    error_message = "vpc_cidr must be a valid IPv4 CIDR with prefix length between 16 and 24."
  }
}

variable "private_subnet_cidrs" {
  description = "Three private subnet CIDRs, one per AZ, used for nodes and pods. Each must sit inside vpc_cidr and not overlap the public subnets."
  type        = list(string)
  default     = ["10.0.0.0/20", "10.0.16.0/20", "10.0.32.0/20"]

  validation {
    condition = length(var.private_subnet_cidrs) == 3 && alltrue([
      for c in var.private_subnet_cidrs : can(cidrnetmask(c)) && tonumber(split("/", c)[1]) >= tonumber(split("/", var.vpc_cidr)[1]) && tonumber(split("/", c)[1]) <= 28
    ])
    error_message = "private_subnet_cidrs must have exactly three valid IPv4 CIDRs, each a prefix of /16 or longer than vpc_cidr and at most /28."
  }
}

variable "public_subnet_cidrs" {
  description = "Three public subnet CIDRs, one per AZ, used for the NAT gateway and load balancers. Each must sit inside vpc_cidr and not overlap the private subnets."
  type        = list(string)
  default     = ["10.0.100.0/24", "10.0.101.0/24", "10.0.102.0/24"]

  validation {
    condition = length(var.public_subnet_cidrs) == 3 && alltrue([
      for c in var.public_subnet_cidrs : can(cidrnetmask(c)) && tonumber(split("/", c)[1]) >= tonumber(split("/", var.vpc_cidr)[1]) && tonumber(split("/", c)[1]) <= 28
    ])
    error_message = "public_subnet_cidrs must have exactly three valid IPv4 CIDRs, each a prefix of /16 or longer than vpc_cidr and at most /28."
  }
}

variable "public_access_cidrs" {
  description = "CIDRs allowed to reach the public EKS API endpoint. Required; no default. 0.0.0.0/0 needs allow_unrestricted_public_access = true."
  type        = list(string)

  validation {
    condition     = length(var.public_access_cidrs) > 0 && alltrue([for c in var.public_access_cidrs : can(cidrnetmask(c))])
    error_message = "public_access_cidrs must be a non-empty list of valid IPv4 CIDRs."
  }

  validation {
    condition     = !contains(var.public_access_cidrs, "0.0.0.0/0") || var.allow_unrestricted_public_access
    error_message = "0.0.0.0/0 is rejected in public_access_cidrs unless allow_unrestricted_public_access is true."
  }
}

variable "allow_unrestricted_public_access" {
  description = "Explicit opt-in that permits 0.0.0.0/0 in public_access_cidrs. Keep false unless the API is intentionally world-reachable."
  type        = bool
  default     = false
}

variable "cluster_admin_principal_arns" {
  description = "IAM role or user ARNs granted AmazonEKSClusterAdminPolicy through EKS access entries. Empty list means no human admin access."
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for a in var.cluster_admin_principal_arns : can(regex("^arn:aws[a-z-]*:iam::[0-9]{12}:(role|user)/.+$", a))])
    error_message = "cluster_admin_principal_arns must contain IAM role or user ARNs."
  }
}

variable "kms_key_administrators" {
  description = "IAM role or user ARNs allowed to administer the EKS secrets KMS key."
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for a in var.kms_key_administrators : can(regex("^arn:aws[a-z-]*:iam::[0-9]{12}:(role|user)/.+$", a))])
    error_message = "kms_key_administrators must contain IAM role or user ARNs."
  }
}

variable "log_retention_days" {
  description = "Retention in days for the EKS control-plane and VPC flow log groups."
  type        = number
  default     = 30

  validation {
    condition     = contains([1, 3, 5, 7, 14, 30, 60, 90, 120, 150, 180, 365, 400, 545, 731, 1096, 1827, 2192, 2557, 2922, 3288, 3653], var.log_retention_days)
    error_message = "log_retention_days must be a value CloudWatch Logs accepts, for example 30 or 365."
  }
}

variable "node_ebs_kms_key_arn" {
  description = "Customer-managed KMS key ARN for node EBS volumes. Null uses the AWS-managed aws/ebs key."
  type        = string
  default     = null

  validation {
    condition     = var.node_ebs_kms_key_arn == null || can(regex("^arn:aws[a-z-]*:kms:[a-z0-9-]+:[0-9]{12}:key/.+$", var.node_ebs_kms_key_arn))
    error_message = "node_ebs_kms_key_arn must be null or a KMS key ARN."
  }
}

variable "node_disk_size_gb" {
  description = "Root EBS volume size in GiB for every node."
  type        = number
  default     = 50

  validation {
    condition     = var.node_disk_size_gb >= 20 && var.node_disk_size_gb <= 500
    error_message = "node_disk_size_gb must be between 20 and 500."
  }
}

variable "imds_hop_limit" {
  description = "IMDSv2 PUT response hop limit for nodes. 1 blocks pods from IMDS; 2 is the documented escape hatch."
  type        = number
  default     = 1

  validation {
    condition     = contains([1, 2], var.imds_hop_limit)
    error_message = "imds_hop_limit must be 1 or 2."
  }
}

variable "system_instance_types" {
  description = "Instance types for the on-demand system node group that runs CriticalAddonsOnly workloads."
  type        = list(string)
  default     = ["t3.medium"]

  validation {
    condition     = length(var.system_instance_types) > 0
    error_message = "system_instance_types must not be empty."
  }
}

variable "general_instance_types" {
  description = "Instance types for the on-demand general node group."
  type        = list(string)
  default     = ["m6i.large"]

  validation {
    condition     = length(var.general_instance_types) > 0
    error_message = "general_instance_types must not be empty."
  }
}

variable "spot_instance_types" {
  description = "Instance types for the spot batch node group. At least two distinct types, of similar size across families."
  type        = list(string)
  default     = ["m6i.large", "m5.large", "m5a.large"]

  validation {
    condition     = length(distinct(var.spot_instance_types)) >= 2
    error_message = "spot_instance_types must contain at least two distinct instance types."
  }
}

variable "system_size" {
  description = "Fixed size of the system node group."
  type = object({
    min     = number
    desired = number
    max     = number
  })
  default = {
    min     = 2
    desired = 2
    max     = 2
  }

  validation {
    condition     = var.system_size.min <= var.system_size.desired && var.system_size.desired <= var.system_size.max
    error_message = "system_size must satisfy min <= desired <= max."
  }
}

variable "general_scaling" {
  description = "Scaling bounds for the on-demand general node group."
  type = object({
    min     = number
    desired = number
    max     = number
  })
  default = {
    min     = 1
    desired = 2
    max     = 4
  }

  validation {
    condition     = var.general_scaling.min < var.general_scaling.max && var.general_scaling.min <= var.general_scaling.desired && var.general_scaling.desired <= var.general_scaling.max
    error_message = "general_scaling must satisfy min < max and min <= desired <= max."
  }
}

variable "spot_scaling" {
  description = "Scaling bounds for the spot batch node group."
  type = object({
    min     = number
    desired = number
    max     = number
  })
  default = {
    min     = 0
    desired = 1
    max     = 5
  }

  validation {
    condition     = var.spot_scaling.min <= var.spot_scaling.desired && var.spot_scaling.desired <= var.spot_scaling.max
    error_message = "spot_scaling must satisfy min <= desired <= max."
  }
}

variable "addon_versions" {
  description = "Managed add-on versions. Defaults are the latest listed for Kubernetes 1.35 and must be confirmed with aws eks describe-addon-versions before apply."
  type = object({
    vpc_cni    = string
    kube_proxy = string
    coredns    = string
    ebs_csi    = string
  })
  default = {
    vpc_cni    = "v1.23.2-eksbuild.12"
    kube_proxy = "v1.35.3-eksbuild.69"
    coredns    = "v1.14.7-eksbuild.35"
    ebs_csi    = "v1.69.0-eksbuild.1"
  }

  validation {
    condition     = alltrue([for v in values(var.addon_versions) : length(v) > 0])
    error_message = "every addon_versions entry must be a non-empty version string."
  }
}

variable "offline_plan" {
  description = "Test hook: skips AWS credential validation and metadata lookups so plan runs with fake credentials. Keep false for real plans."
  type        = bool
  default     = false
}
