package test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	test_structure "github.com/gruntwork-io/terratest/modules/test-structure"
	"github.com/stretchr/testify/require"
)

const (
	terraformRoot   = "../../terraform"
	minK8sVersion   = "1.35"
	clusterName     = "eks-plan-test"
	testVarFilePath = "testdata/plan.tfvars"
	overrideFile    = "testdata/providers_override.tf"
)

// Pinned add-on versions, taken from the addon_versions defaults in terraform/variables.tf.
var pinnedAddonVersions = map[string]string{
	"vpc-cni":            "v1.23.2-eksbuild.12",
	"kube-proxy":         "v1.35.3-eksbuild.69",
	"coredns":            "v1.14.7-eksbuild.35",
	"aws-ebs-csi-driver": "v1.69.0-eksbuild.1",
}

var fakeAWSEnv = map[string]string{
	"AWS_ACCESS_KEY_ID":         "fake",
	"AWS_SECRET_ACCESS_KEY":     "fake",
	"AWS_EC2_METADATA_DISABLED": "true",
}

// planOptions copies terraform/ to a temp dir, adds the offline provider override, and returns plan-only options.
// Only InitAndPlan* helpers may be used with these options.
func planOptions(t *testing.T, vars map[string]interface{}) *terraform.Options {
	t.Helper()
	dir := test_structure.CopyTerraformFolderToTemp(t, terraformRoot, ".")
	copyFile(t, overrideFile, filepath.Join(dir, "providers_override.tf"))
	varFile, err := filepath.Abs(testVarFilePath)
	require.NoError(t, err)
	return &terraform.Options{
		TerraformDir:         dir,
		VarFiles:             []string{varFile},
		Vars:                 vars,
		SetVarsAfterVarFiles: true,
		PlanFilePath:         filepath.Join(dir, "tfplan.binary"),
		EnvVars:              fakeAWSEnv,
		NoColor:              true,
		ExtraArgs:            terraform.ExtraArgs{Init: []string{"-backend=false"}},
	}
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(dst, data, 0o600))
}

var (
	sharedPlanOnce sync.Once
	sharedPlan     *terraform.PlanStruct
	sharedPlanErr  error
)

// basePlan runs one plan-only plan with testdata/plan.tfvars and shares it across the positive tests.
func basePlan(t *testing.T) *terraform.PlanStruct {
	t.Helper()
	sharedPlanOnce.Do(func() {
		sharedPlan, sharedPlanErr = terraform.InitAndPlanAndShowWithStructE(t, planOptions(t, nil))
	})
	require.NoError(t, sharedPlanErr, "terraform plan failed; the error is in the log above")
	require.NotNil(t, sharedPlan)
	return sharedPlan
}

func plannedValues(t *testing.T, plan *terraform.PlanStruct, addr string) map[string]interface{} {
	t.Helper()
	r, ok := plan.ResourcePlannedValuesMap[addr]
	require.Truef(t, ok, "resource %s is not in the plan", addr)
	return r.AttributeValues
}

// plannedChange returns the after and after_unknown maps of a resource change.
func plannedChange(t *testing.T, plan *terraform.PlanStruct, addr string) (map[string]interface{}, map[string]interface{}) {
	t.Helper()
	ch, ok := plan.ResourceChangesMap[addr]
	require.Truef(t, ok, "resource %s is not in the plan", addr)
	require.Truef(t, ch.Change.Actions.Create(), "resource %s is not planned for creation", addr)
	after, _ := ch.Change.After.(map[string]interface{})
	unknown, _ := ch.Change.AfterUnknown.(map[string]interface{})
	return after, unknown
}

// matchingAddresses returns the sorted planned addresses that match the pattern.
func matchingAddresses(plan *terraform.PlanStruct, pattern string) []string {
	re := regexp.MustCompile(pattern)
	var out []string
	for addr := range plan.ResourceChangesMap {
		if re.MatchString(addr) {
			out = append(out, addr)
		}
	}
	sort.Strings(out)
	return out
}

// setOrUnknown asserts a value is known at plan time or is computed from a resource created in the same plan.
func setOrUnknown(t *testing.T, after, unknown map[string]interface{}, key string) {
	t.Helper()
	if v, ok := after[key]; ok && v != nil {
		return
	}
	require.Equalf(t, true, unknown[key], "attribute %s must be set or computed in the plan", key)
}

// single returns the only element of a nested block.
func single(t *testing.T, attrs map[string]interface{}, key string) map[string]interface{} {
	t.Helper()
	list, ok := attrs[key].([]interface{})
	require.Truef(t, ok && len(list) == 1, "expected exactly one %q block", key)
	block, ok := list[0].(map[string]interface{})
	require.Truef(t, ok, "block %q is not an object", key)
	return block
}

func strs(t *testing.T, v interface{}) []string {
	t.Helper()
	list, ok := v.([]interface{})
	require.Truef(t, ok, "expected a list, got %T", v)
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		require.Truef(t, ok, "expected a string list item, got %T", item)
		out = append(out, s)
	}
	return out
}

func strMap(t *testing.T, v interface{}) map[string]string {
	t.Helper()
	m, ok := v.(map[string]interface{})
	require.Truef(t, ok, "expected a map, got %T", v)
	out := make(map[string]string, len(m))
	for k, item := range m {
		s, ok := item.(string)
		require.Truef(t, ok, "expected string value for %q, got %T", k, item)
		out[k] = s
	}
	return out
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// policyNames returns the trailing name of each managed policy ARN, sorted.
func policyNames(t *testing.T, arns []string) []string {
	t.Helper()
	out := make([]string, 0, len(arns))
	for _, arn := range arns {
		out = append(out, arn[strings.LastIndex(arn, "/")+1:])
	}
	return sortedCopy(out)
}

// atLeast reports whether a dotted Kubernetes minor version such as 1.35 is >= min.
func atLeast(t *testing.T, version, min string) bool {
	t.Helper()
	parse := func(v string) (int, int) {
		parts := strings.Split(v, ".")
		require.Len(t, parts, 2, "version %q must be major.minor", v)
		major, err := strconv.Atoi(parts[0])
		require.NoError(t, err)
		minor, err := strconv.Atoi(parts[1])
		require.NoError(t, err)
		return major, minor
	}
	vMajor, vMinor := parse(version)
	mMajor, mMinor := parse(min)
	return vMajor > mMajor || (vMajor == mMajor && vMinor >= mMinor)
}

// configJSON returns the configuration expressions of a root-module resource or data source.
func configJSON(t *testing.T, plan *terraform.PlanStruct, addr string) string {
	t.Helper()
	for _, r := range plan.RawPlan.Config.RootModule.Resources {
		if r.Address == addr {
			b, err := json.Marshal(r.Expressions)
			require.NoError(t, err)
			return string(b)
		}
	}
	require.Failf(t, "configuration not found", "no root configuration for %s", addr)
	return ""
}
