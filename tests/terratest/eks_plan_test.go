package test

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/require"
)

var (
	expectedAZs          = []string{"ap-south-1a", "ap-south-1b", "ap-south-1c"}
	expectedPrivateCIDRs = []string{"10.0.0.0/20", "10.0.16.0/20", "10.0.32.0/20"}
	expectedPublicCIDRs  = []string{"10.0.100.0/24", "10.0.101.0/24", "10.0.102.0/24"}
	expectedLogTypes     = []string{"api", "audit", "authenticator", "controllerManager", "scheduler"}
	expectedNodeGroups   = []string{"general", "spot", "system"}
	expectedIRSASubjects = map[string]interface{}{
		"vpc_cni":              "kube-system:aws-node",
		"ebs_csi":              "kube-system:ebs-csi-controller-sa",
		"karpenter_controller": "karpenter:karpenter",
	}
)

// Covers FR-01, FR-02, FR-03, FR-04.
func TestVPCSubnetsNATAndELBTags(t *testing.T) {
	plan := basePlan(t)

	vpc, _ := plannedChange(t, plan, "module.vpc.aws_vpc.this[0]")
	require.Equal(t, "10.0.0.0/16", vpc["cidr_block"])

	require.Len(t, matchingAddresses(plan, `^module\.vpc\.aws_subnet\.private\[\d+\]$`), 3)
	require.Len(t, matchingAddresses(plan, `^module\.vpc\.aws_subnet\.public\[\d+\]$`), 3)

	var privateAZs, publicAZs, privateCIDRs, publicCIDRs []string
	for i := 0; i < 3; i++ {
		priv := plannedValues(t, plan, fmt.Sprintf("module.vpc.aws_subnet.private[%d]", i))
		pub := plannedValues(t, plan, fmt.Sprintf("module.vpc.aws_subnet.public[%d]", i))
		privTags := strMap(t, priv["tags"])
		pubTags := strMap(t, pub["tags"])

		privateAZs = append(privateAZs, str(t, priv, "availability_zone"))
		publicAZs = append(publicAZs, str(t, pub, "availability_zone"))
		privateCIDRs = append(privateCIDRs, str(t, priv, "cidr_block"))
		publicCIDRs = append(publicCIDRs, str(t, pub, "cidr_block"))

		require.Equal(t, "1", privTags["kubernetes.io/role/internal-elb"])
		require.Equal(t, "1", pubTags["kubernetes.io/role/elb"])
		require.Equal(t, "shared", privTags["kubernetes.io/cluster/"+clusterName])
		require.Equal(t, "shared", pubTags["kubernetes.io/cluster/"+clusterName])
		require.Equal(t, clusterName, privTags["karpenter.sh/discovery"])
	}
	require.ElementsMatch(t, expectedAZs, privateAZs)
	require.ElementsMatch(t, expectedAZs, publicAZs)
	require.ElementsMatch(t, expectedPrivateCIDRs, privateCIDRs)
	require.ElementsMatch(t, expectedPublicCIDRs, publicCIDRs)

	require.Len(t, matchingAddresses(plan, `^module\.vpc\.aws_nat_gateway\.this\[\d+\]$`), 1)
}

// Covers FR-06, FR-07, FR-08, FR-09.
func TestEKSControlPlaneEndpointSecretsAndLogging(t *testing.T) {
	plan := basePlan(t)

	cluster, _ := plannedChange(t, plan, "module.eks.aws_eks_cluster.this[0]")
	version := str(t, cluster, "version")
	require.Truef(t, atLeast(t, version, minK8sVersion), "cluster version %s must be >= %s", version, minK8sVersion)

	vpcConfig := single(t, cluster, "vpc_config")
	require.Equal(t, true, vpcConfig["endpoint_private_access"])
	require.Equal(t, true, vpcConfig["endpoint_public_access"])
	require.Equal(t, []string{"203.0.113.10/32"}, strs(t, vpcConfig["public_access_cidrs"]))

	encryption := single(t, cluster, "encryption_config")
	require.Equal(t, []string{"secrets"}, strs(t, encryption["resources"]))

	require.Equal(t, expectedLogTypes, sortedCopy(strs(t, cluster["enabled_cluster_log_types"])))

	kms := plannedValues(t, plan, "module.eks.module.kms.aws_kms_key.this[0]")
	require.Equal(t, true, kms["enable_key_rotation"])

	logGroup, logUnknown := plannedChange(t, plan, "module.eks.aws_cloudwatch_log_group.this[0]")
	require.EqualValues(t, 30, logGroup["retention_in_days"])
	setOrUnknown(t, logGroup, logUnknown, "kms_key_id")
}

// Covers FR-10, FR-11, FR-12, FR-13, FR-14, FR-15, FR-16, FR-22.
func TestManagedNodeGroups(t *testing.T) {
	plan := basePlan(t)

	groupAddrs := matchingAddresses(plan, `^module\.eks\.module\.eks_managed_node_group\["[^"]+"\]\.aws_eks_node_group\.this\[0\]$`)
	require.Len(t, groupAddrs, 3, "exactly three managed node groups are expected")

	groupPrefix := func(name string) string {
		return fmt.Sprintf(`module.eks.module.eks_managed_node_group["%s"]`, name)
	}

	system, _ := plannedChange(t, plan, groupPrefix("system")+".aws_eks_node_group.this[0]")
	require.Equal(t, "ON_DEMAND", system["capacity_type"])
	require.Equal(t, []string{"t3.medium"}, strs(t, system["instance_types"]))
	require.Equal(t, map[string]string{"workload": "system"}, strMap(t, system["labels"]))
	require.Equal(t, []interface{}{map[string]interface{}{"key": "CriticalAddonsOnly", "value": "true", "effect": "NO_SCHEDULE"}}, system["taint"])
	sysScale := single(t, system, "scaling_config")
	require.EqualValues(t, 2, sysScale["min_size"])
	require.EqualValues(t, 2, sysScale["desired_size"])
	require.EqualValues(t, 2, sysScale["max_size"])

	general, _ := plannedChange(t, plan, groupPrefix("general")+".aws_eks_node_group.this[0]")
	require.Equal(t, "ON_DEMAND", general["capacity_type"])
	require.Equal(t, map[string]string{"workload": "general"}, strMap(t, general["labels"]))
	require.Empty(t, general["taint"])
	genScale := single(t, general, "scaling_config")
	require.Less(t, genScale["min_size"], genScale["max_size"])
	require.LessOrEqual(t, genScale["min_size"], genScale["desired_size"])
	require.LessOrEqual(t, genScale["desired_size"], genScale["max_size"])

	spot, _ := plannedChange(t, plan, groupPrefix("spot")+".aws_eks_node_group.this[0]")
	require.Equal(t, "SPOT", spot["capacity_type"])
	require.Equal(t, map[string]string{"workload": "batch"}, strMap(t, spot["labels"]))
	require.GreaterOrEqual(t, len(uniq(strs(t, spot["instance_types"]))), 2)

	for _, name := range expectedNodeGroups {
		lt := plannedValues(t, plan, groupPrefix(name)+".aws_launch_template.this[0]")
		meta := single(t, lt, "metadata_options")
		require.Equal(t, "required", meta["http_tokens"])
		require.Equal(t, "enabled", meta["http_endpoint"])
		require.EqualValues(t, 1, meta["http_put_response_hop_limit"])

		ebs := single(t, single(t, lt, "block_device_mappings"), "ebs")
		require.Equal(t, true, ebs["encrypted"])

		attachments := matchingAddresses(plan, `^`+regexp.QuoteMeta(groupPrefix(name))+`\.aws_iam_role_policy_attachment\.this\[`)
		var arns []string
		for _, addr := range attachments {
			after, _ := plannedChange(t, plan, addr)
			arns = append(arns, str(t, after, "policy_arn"))
		}
		require.Equal(t, []string{"AmazonEC2ContainerRegistryReadOnly", "AmazonEKSWorkerNodePolicy"}, policyNames(t, arns),
			"node group %s must attach only worker and ECR read-only policies", name)
	}

	nodeSG := plannedValues(t, plan, "module.eks.aws_security_group.node[0]")
	require.Equal(t, clusterName, strMap(t, nodeSG["tags_all"])["karpenter.sh/discovery"])
}

// Covers FR-17, FR-18, FR-19, FR-20, FR-21.
func TestOIDCIRSAAndManagedAddons(t *testing.T) {
	plan := basePlan(t)

	plannedChange(t, plan, "module.eks.aws_iam_openid_connect_provider.oidc_provider[0]")

	for addr, suffix := range map[string]string{
		"aws_iam_role.vpc_cni": "-vpc-cni",
		"aws_iam_role.ebs_csi": "-ebs-csi",
	} {
		after, unknown := plannedChange(t, plan, addr)
		require.Equal(t, clusterName+suffix, after["name"])
		setOrUnknown(t, after, unknown, "assume_role_policy")
	}

	trust := configJSON(t, plan, "data.aws_iam_policy_document.irsa_trust")
	require.Contains(t, trust, "sts:AssumeRoleWithWebIdentity")
	require.Contains(t, trust, "sts.amazonaws.com")
	require.GreaterOrEqual(t, strings.Count(trust, "StringEquals"), 2)

	subjects := plan.RawPlan.OutputChanges["irsa_subjects"]
	require.NotNil(t, subjects, "irsa_subjects output is missing")
	require.Equal(t, expectedIRSASubjects, subjects.After)

	for addr, name := range map[string]string{
		`module.eks.aws_eks_addon.before_compute["vpc-cni"]`:    "vpc-cni",
		`module.eks.aws_eks_addon.before_compute["kube-proxy"]`: "kube-proxy",
		`module.eks.aws_eks_addon.this["coredns"]`:              "coredns",
		`module.eks.aws_eks_addon.this["aws-ebs-csi-driver"]`:   "aws-ebs-csi-driver",
	} {
		after, _ := plannedChange(t, plan, addr)
		require.Equal(t, name, after["addon_name"])
		require.Equal(t, pinnedAddonVersions[name], after["addon_version"], "add-on %s version", name)
	}

	vpcCNI, vpcCNIUnknown := plannedChange(t, plan, `module.eks.aws_eks_addon.before_compute["vpc-cni"]`)
	setOrUnknown(t, vpcCNI, vpcCNIUnknown, "service_account_role_arn")
	ebsCSI, ebsCSIUnknown := plannedChange(t, plan, `module.eks.aws_eks_addon.this["aws-ebs-csi-driver"]`)
	setOrUnknown(t, ebsCSI, ebsCSIUnknown, "service_account_role_arn")

	require.Contains(t, tolerationKeys(t, plan, `module.eks.aws_eks_addon.this["coredns"]`), "CriticalAddonsOnly")
	require.Contains(t, tolerationKeys(t, plan, `module.eks.aws_eks_addon.this["aws-ebs-csi-driver"]`, "controller"), "CriticalAddonsOnly")
}

// Covers FR-27, FR-28.
func TestKarpenterNodeRoleQueueAndEventRules(t *testing.T) {
	plan := basePlan(t)

	plannedChange(t, plan, "module.karpenter.aws_iam_role.node[0]")
	plannedChange(t, plan, "module.karpenter.aws_iam_instance_profile.this[0]")
	plannedChange(t, plan, "module.karpenter.aws_eks_access_entry.node[0]")
	plannedChange(t, plan, "module.karpenter.aws_iam_role.controller[0]")

	var arns []string
	for _, addr := range matchingAddresses(plan, `^module\.karpenter\.aws_iam_role_policy_attachment\.node\[`) {
		after, _ := plannedChange(t, plan, addr)
		arns = append(arns, str(t, after, "policy_arn"))
	}
	require.Equal(t, []string{"AmazonEC2ContainerRegistryReadOnly", "AmazonEKSWorkerNodePolicy"}, policyNames(t, arns))

	queue, _ := plannedChange(t, plan, "module.karpenter.aws_sqs_queue.this[0]")
	require.Equal(t, clusterName, queue["name"])
	require.Equal(t, true, queue["sqs_managed_sse_enabled"])
	plannedChange(t, plan, "module.karpenter.aws_sqs_queue_policy.this[0]")

	require.Len(t, matchingAddresses(plan, `^module\.karpenter\.aws_cloudwatch_event_rule\.this\["[^"]+"\]$`), 4)
	for _, key := range []string{"health_event", "spot_interrupt", "instance_rebalance", "instance_state_change"} {
		plannedChange(t, plan, fmt.Sprintf(`module.karpenter.aws_cloudwatch_event_rule.this["%s"]`, key))
		plannedChange(t, plan, fmt.Sprintf(`module.karpenter.aws_cloudwatch_event_target.this["%s"]`, key))
	}
}

// Covers FR-23. Required default tags have no requirement ID (Plan 001 section 2).
func TestFlowLogsAndRequiredTags(t *testing.T) {
	plan := basePlan(t)

	flowLog := plannedValues(t, plan, "module.vpc.aws_flow_log.this[0]")
	require.Equal(t, "ALL", flowLog["traffic_type"])

	flowGroup, flowUnknown := plannedChange(t, plan, "module.vpc.aws_cloudwatch_log_group.flow_log[0]")
	require.EqualValues(t, 30, flowGroup["retention_in_days"])
	setOrUnknown(t, flowGroup, flowUnknown, "kms_key_id")

	logsKey := plannedValues(t, plan, "aws_kms_key.logs")
	require.Equal(t, true, logsKey["enable_key_rotation"])

	checked := 0
	for addr, r := range plan.ResourcePlannedValuesMap {
		tags, ok := r.AttributeValues["tags_all"].(map[string]interface{})
		if string(r.Mode) != "managed" || !ok {
			continue
		}
		checked++
		require.NotEmptyf(t, tags["Project"], "resource %s is missing the Project tag", addr)
		require.NotEmptyf(t, tags["Environment"], "resource %s is missing the Environment tag", addr)
		require.Equalf(t, "terraform", tags["ManagedBy"], "resource %s has the wrong ManagedBy tag", addr)
	}
	require.Greater(t, checked, 0, "no managed resources with tags_all were found in the plan")
}

// Covers FR-24.
func TestOutputsAreNonSensitiveAndComplete(t *testing.T) {
	plan := basePlan(t)

	for _, name := range []string{
		"cluster_name", "cluster_endpoint", "cluster_oidc_issuer_url", "oidc_provider_arn", "node_group_names",
		"vpc_id", "private_subnet_ids", "public_subnet_ids", "karpenter_node_role_name",
		"karpenter_controller_role_arn", "karpenter_queue_name", "irsa_subjects",
	} {
		out, ok := plan.RawPlan.OutputChanges[name]
		require.Truef(t, ok, "output %s is missing", name)
		require.Equalf(t, false, out.AfterSensitive, "output %s must not be sensitive", name)
	}

	require.Equal(t, expectedNodeGroups, strs(t, plan.RawPlan.OutputChanges["node_group_names"].After))
	require.Equal(t, clusterName, plan.RawPlan.OutputChanges["cluster_name"].After)
}

// tolerationKeys decodes a add-on configuration_values JSON string and returns the toleration keys under parent.
func tolerationKeys(t *testing.T, plan *terraform.PlanStruct, addr string, parent ...string) []string {
	t.Helper()
	var node map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(str(t, plannedValues(t, plan, addr), "configuration_values")), &node))
	for _, p := range parent {
		node, _ = node[p].(map[string]interface{})
	}
	var keys []string
	tolerations, _ := node["tolerations"].([]interface{})
	for _, tol := range tolerations {
		if m, ok := tol.(map[string]interface{}); ok {
			keys = append(keys, str(t, m, "key"))
		}
	}
	return keys
}

func str(t *testing.T, m map[string]interface{}, key string) string {
	t.Helper()
	s, ok := m[key].(string)
	require.Truef(t, ok, "attribute %s must be a known string", key)
	return s
}

func uniq(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
