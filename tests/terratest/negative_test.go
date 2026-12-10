package test

import (
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/require"
)

// Each case must fail InitAndPlanE and the failure output must contain the variable validation message.
// Covers FR-02, FR-06, FR-07, FR-09 and NFR-06 (validation of bounded inputs).
func TestNegativeInvalidInputsFailPlan(t *testing.T) {
	cases := []struct {
		name    string
		covers  string
		vars    map[string]interface{}
		message string
	}{
		{
			name:    "vpc CIDR prefix outside /16-/24",
			covers:  "FR-02, NFR-06",
			vars:    map[string]interface{}{"vpc_cidr": "10.0.0.0/8"},
			message: "vpc_cidr must be a valid IPv4 CIDR with prefix length between 16 and 24",
		},
		{
			name:    "private subnet CIDR is not a valid CIDR",
			covers:  "FR-02, NFR-06",
			vars:    map[string]interface{}{"private_subnet_cidrs": []string{"10.0.0.0/33", "10.0.16.0/20", "10.0.32.0/20"}},
			message: "private_subnet_cidrs must have exactly three valid IPv4 CIDRs",
		},
		{
			name:    "even number of AZs",
			covers:  "FR-02, NFR-06",
			vars:    map[string]interface{}{"azs": []string{"ap-south-1a", "ap-south-1b"}},
			message: "azs must be null or three distinct zones",
		},
		{
			name:    "kubernetes version 1.31 is below the 1.35 floor",
			covers:  "FR-06",
			vars:    map[string]interface{}{"kubernetes_version": "1.31"},
			message: "kubernetes_version",
		},
		{
			name:    "kubernetes version 1.34 is below the 1.35 floor",
			covers:  "FR-06",
			vars:    map[string]interface{}{"kubernetes_version": "1.34"},
			message: "kubernetes_version",
		},
		{
			name:    "public endpoint open to 0.0.0.0/0 without opt-in",
			covers:  "FR-07",
			vars:    map[string]interface{}{"public_access_cidrs": []string{"0.0.0.0/0"}},
			message: "0.0.0.0/0 is rejected in public_access_cidrs",
		},
		{
			name:    "log retention not accepted by CloudWatch",
			covers:  "FR-09",
			vars:    map[string]interface{}{"log_retention_days": 31},
			message: "log_retention_days must be a value CloudWatch Logs accepts",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name+" ["+tc.covers+"]", func(t *testing.T) {
			t.Parallel()
			out, err := terraform.InitAndPlanE(t, planOptions(t, tc.vars))
			require.Error(t, err, "plan must fail for: %s", tc.name)
			require.Containsf(t, out+err.Error(), tc.message, "plan failed for the wrong reason")
		})
	}
}
