# Fake, non-sensitive plan inputs. Account IDs are AWS documentation placeholders.
region       = "ap-south-1"
cluster_name = "eks-plan-test"

azs = ["ap-south-1a", "ap-south-1b", "ap-south-1c"]

vpc_cidr             = "10.0.0.0/16"
private_subnet_cidrs = ["10.0.0.0/20", "10.0.16.0/20", "10.0.32.0/20"]
public_subnet_cidrs  = ["10.0.100.0/24", "10.0.101.0/24", "10.0.102.0/24"]

# RFC 5737 documentation range.
public_access_cidrs = ["203.0.113.10/32"]

cluster_admin_principal_arns = ["arn:aws:iam::123456789012:role/test-cluster-admin"]
kms_key_administrators       = ["arn:aws:iam::123456789012:role/test-kms-admin"]
