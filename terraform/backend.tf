# terraform {
#   backend "s3" {
#     bucket         = "<state-bucket>" # created out of band
#     key            = "eks/001/terraform.tfstate"
#     region         = "ap-south-1"
#     encrypt        = true
#     kms_key_id     = "<state-kms-key-arn>"
#     use_lockfile   = true # or dynamodb_table = "<lock-table>" on Terraform < 1.10
#   }
# }
