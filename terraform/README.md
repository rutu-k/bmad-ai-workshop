# EKS cluster (spec 001)

Plan-only Terraform root module for the production-style EKS cluster. Nothing here is applied by the repo.

Stub: the runbook, backend setup and no-apply policy are written by the docs stage (`docs/`).

Checks: `terraform fmt -check -recursive`, `terraform init -backend=false`, `terraform validate`, `tflint`, `checkov -d .`.
