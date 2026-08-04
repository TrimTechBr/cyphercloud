package azure

import (
	"context"
	"fmt"
	"strings"
)

// resourceTypeAliases maps a user-typed kind to its canonical Azure resource
// provider namespace/type. Beyond the original hand-picked set (kept as-is,
// first block below), every short code from the Cloud Adoption Framework's
// official abbreviation list is included too:
// https://learn.microsoft.com/en-us/azure/cloud-adoption-framework/ready/azure-best-practices/resource-abbreviations
//
// Two rows from that list are deliberately NOT mirrored literally:
//   - "rg" / resource group -> the CAF page's literal type
//     ("Microsoft.Resources/resourceGroups") is NOT what this codebase uses;
//     "rg"/"resourcegroup" already point at the ResourceGroupType sentinel
//     (kql.ResourceGroupType, "Microsoft.Resources/subscriptions/resourceGroups")
//     that TableFor() special-cases to route to the ResourceContainers table.
//     Overwriting it would silently break resource-group queries.
//   - "DNS" / "DNS zone" -> the CAF page gives "<DNS domain name>" as the
//     abbreviation, a descriptive placeholder, not a real short code.
//
// Two CAF abbreviations collide with each other across different resource
// types and were split to keep the map literal (and lookups) unambiguous:
//   - "proj" (Foundry account project vs. Foundry hub project) -> aiproj /
//     mlproj.
//   - "afd" (Front Door Standard/Premium vs. Front Door classic) -> afd
//     (kept for the current Standard/Premium SKU) / afdclassic.
//
// A handful of CAF types share one resource provider namespace and are only
// distinguished by an ARM `kind` property Azure Resource Graph's `type`
// column can't filter on (e.g. every Cognitive Services flavor -- Computer
// Vision, OpenAI, Speech, ...). Their aliases below all resolve to the same
// broader type; narrow further with a WHERE clause on `.kind` if needed.
var resourceTypeAliases = map[string]string{
	"vm":              "Microsoft.Compute/virtualMachines",
	"vms":             "Microsoft.Compute/virtualMachines",
	"disk":            "Microsoft.Compute/disks",
	"storage":         "Microsoft.Storage/storageAccounts",
	"storageaccount":  "Microsoft.Storage/storageAccounts",
	"vnet":            "Microsoft.Network/virtualNetworks",
	"nsg":             "Microsoft.Network/networkSecurityGroups",
	"publicip":        "Microsoft.Network/publicIPAddresses",
	"loadbalancer":    "Microsoft.Network/loadBalancers",
	"nic":             "Microsoft.Network/networkInterfaces",
	"aks":             "Microsoft.ContainerService/managedClusters",
	"sql":             "Microsoft.Sql/servers",
	"sqldb":           "Microsoft.Sql/servers/databases",
	"cosmosdb":        "Microsoft.DocumentDB/databaseAccounts",
	"keyvault":        "Microsoft.KeyVault/vaults",
	"appservice":      "Microsoft.Web/sites",
	"webapp":          "Microsoft.Web/sites",
	"functionapp":     "Microsoft.Web/sites",
	"acr":             "Microsoft.ContainerRegistry/registries",
	"appinsights":     "Microsoft.Insights/components",
	"logworkspace":    "Microsoft.OperationalInsights/workspaces",
	"redis":           "Microsoft.Cache/Redis",
	"servicebus":      "Microsoft.ServiceBus/namespaces",
	"eventhub":        "Microsoft.EventHub/namespaces",
	"apim":            "Microsoft.ApiManagement/service",
	"cdn":             "Microsoft.Cdn/profiles",
	"trafficmanager":  "Microsoft.Network/trafficManagerProfiles",
	"appgateway":      "Microsoft.Network/applicationGateways",
	"managedidentity": "Microsoft.ManagedIdentity/userAssignedIdentities",
	"resourcegroup":   "Microsoft.Resources/subscriptions/resourceGroups",
	"rg":              "Microsoft.Resources/subscriptions/resourceGroups",
	"subscription":    "Microsoft.Resources/subscriptions",
	"subscriptions":   "Microsoft.Resources/subscriptions",
	"sub":             "Microsoft.Resources/subscriptions",
	"managementgroup":  "Microsoft.Management/managementGroups",
	"managementgroups": "Microsoft.Management/managementGroups",

	// --- CAF: AI + machine learning ---
	"srch":   "Microsoft.Search/searchServices",
	"ais":    "Microsoft.CognitiveServices/accounts",
	"aif":    "Microsoft.CognitiveServices/accounts",
	"aiproj": "Microsoft.CognitiveServices/accounts/projects",
	"hub":    "Microsoft.MachineLearningServices/workspaces",
	"mlproj": "Microsoft.MachineLearningServices/workspaces",
	"avi":    "Microsoft.VideoIndexer/accounts",
	"mlw":    "Microsoft.MachineLearningServices/workspaces",
	"oai":    "Microsoft.CognitiveServices/accounts",
	"bot":    "Microsoft.BotService/botServices",
	"cv":     "Microsoft.CognitiveServices/accounts",
	"cm":     "Microsoft.CognitiveServices/accounts",
	"cs":     "Microsoft.CognitiveServices/accounts",
	"cstv":   "Microsoft.CognitiveServices/accounts",
	"cstvt":  "Microsoft.CognitiveServices/accounts",
	"di":     "Microsoft.CognitiveServices/accounts",
	"face":   "Microsoft.CognitiveServices/accounts",
	"hi":     "Microsoft.CognitiveServices/accounts",
	"ir":     "Microsoft.CognitiveServices/accounts",
	"lang":   "Microsoft.CognitiveServices/accounts",
	"spch":   "Microsoft.CognitiveServices/accounts",
	"trsl":   "Microsoft.CognitiveServices/accounts",

	// --- CAF: Analytics and IoT ---
	"as":     "Microsoft.AnalysisServices/servers",
	"dbac":   "Microsoft.Databricks/workspaces/accessConnectors",
	"dbw":    "Microsoft.Databricks/workspaces",
	"dec":    "Microsoft.Kusto/clusters",
	"dedb":   "Microsoft.Kusto/clusters/databases",
	"adf":    "Microsoft.DataFactory/factories",
	"dt":     "Microsoft.DigitalTwins/digitalTwinsInstances",
	"asa":    "Microsoft.StreamAnalytics/cluster",
	"synplh": "Microsoft.Synapse/privateLinkHubs",
	"syndp":  "Microsoft.Synapse/workspaces/sqlPools",
	"synsp":  "Microsoft.Synapse/workspaces/bigDataPools",
	"synw":   "Microsoft.Synapse/workspaces",
	"dls":    "Microsoft.DataLakeStore/accounts",
	"evhns":  "Microsoft.EventHub/namespaces",
	"evh":    "Microsoft.EventHub/namespaces/eventHubs",
	"evgd":   "Microsoft.EventGrid/domains",
	"evgns":  "Microsoft.EventGrid/namespaces",
	"evgs":   "Microsoft.EventGrid/eventSubscriptions",
	"evgt":   "Microsoft.EventGrid/domains/topics",
	"egst":   "Microsoft.EventGrid/systemTopics",
	"fc":     "Microsoft.Fabric/capacities",
	"hadoop": "Microsoft.HDInsight/clusters",
	"hbase":  "Microsoft.HDInsight/clusters",
	"kafka":  "Microsoft.HDInsight/clusters",
	"spark":  "Microsoft.HDInsight/clusters",
	"storm":  "Microsoft.HDInsight/clusters",
	"mls":    "Microsoft.HDInsight/clusters",
	"iot":    "Microsoft.Devices/IotHubs",
	"provs":  "Microsoft.Devices/provisioningServices",
	"pcert":  "Microsoft.Devices/provisioningServices/certificates",
	"pbi":    "Microsoft.PowerBIDedicated/capacities",
	"tsi":    "Microsoft.TimeSeriesInsights/environments",

	// --- CAF: Compute and web ---
	"ase":    "Microsoft.Web/hostingEnvironments",
	"asp":    "Microsoft.Web/serverFarms",
	"lt":     "Microsoft.LoadTestService/loadTests",
	"avail":  "Microsoft.Compute/availabilitySets",
	"arcs":   "Microsoft.HybridCompute/machines",
	"arck":   "Microsoft.Kubernetes/connectedClusters",
	"pls":    "Microsoft.HybridCompute/privateLinkScopes",
	"arcgw":  "Microsoft.HybridCompute/gateways",
	"ba":     "Microsoft.Batch/batchAccounts",
	"cld":    "Microsoft.Compute/cloudServices",
	"acs":    "Microsoft.Communication/communicationServices",
	"des":    "Microsoft.Compute/diskEncryptionSets",
	"func":   "Microsoft.Web/sites",
	"gal":    "Microsoft.Compute/galleries",
	"host":   "Microsoft.Web/hostingEnvironments",
	"it":     "Microsoft.VirtualMachineImages/imageTemplates",
	"osdisk": "Microsoft.Compute/disks",
	"ntf":    "Microsoft.NotificationHubs/namespaces/notificationHubs",
	"ntfns":  "Microsoft.NotificationHubs/namespaces",
	"ppg":    "Microsoft.Compute/proximityPlacementGroups",
	"rpc":    "Microsoft.Compute/restorePointCollections",
	"snap":   "Microsoft.Compute/snapshots",
	"stapp":  "Microsoft.Web/staticSites",
	"vmss":   "Microsoft.Compute/virtualMachineScaleSets",
	"mc":     "Microsoft.Maintenance/maintenanceConfigurations",
	"stvm":   "Microsoft.Storage/storageAccounts",
	"app":    "Microsoft.Web/sites",

	// --- CAF: Containers ---
	"npsystem": "Microsoft.ContainerService/managedClusters/agentPools",
	"np":       "Microsoft.ContainerService/managedClusters/agentPools",
	"ca":       "Microsoft.App/containerApps",
	"cae":      "Microsoft.App/managedEnvironments",
	"caj":      "Microsoft.App/jobs",
	"cr":       "Microsoft.ContainerRegistry/registries",
	"ci":       "Microsoft.ContainerInstance/containerGroups",
	"sf":       "Microsoft.ServiceFabric/clusters",
	"sfmc":     "Microsoft.ServiceFabric/managedClusters",

	// --- CAF: Databases ---
	"cosmos":  "Microsoft.DocumentDB/databaseAccounts/sqlDatabases",
	"coscas":  "Microsoft.DocumentDB/databaseAccounts",
	"cosmon":  "Microsoft.DocumentDB/databaseAccounts",
	"cosno":   "Microsoft.DocumentDB/databaseAccounts",
	"costab":  "Microsoft.DocumentDB/databaseAccounts",
	"cosgrm":  "Microsoft.DocumentDB/databaseAccounts",
	"cospos":  "Microsoft.DBforPostgreSQL/serverGroupsv2",
	"amr":     "Microsoft.Cache/RedisEnterprise",
	"sqlja":   "Microsoft.Sql/servers/jobAgents",
	"sqlep":   "Microsoft.Sql/servers/elasticpool",
	"mysql":   "Microsoft.DBforMySQL/servers",
	"pgsql":   "Microsoft.DBforPostgreSQL/flexibleServers",
	"sqlmi":   "Microsoft.Sql/managedInstances",

	// --- CAF: Developer tools ---
	"appcs": "Microsoft.AppConfiguration/configurationStores",
	"map":   "Microsoft.Maps/accounts",
	"sigr":  "Microsoft.SignalRService/SignalR",
	"wps":   "Microsoft.SignalRService/webPubSub",

	// --- CAF: DevOps ---
	"amg": "Microsoft.Dashboard/grafana",
	"mdp": "Microsoft.DevOpsInfrastructure/pools",

	// --- CAF: Integration ---
	"ia":   "Microsoft.Logic/integrationAccounts",
	"logic": "Microsoft.Logic/workflows",
	"sbns": "Microsoft.ServiceBus/namespaces",
	"sbq":  "Microsoft.ServiceBus/namespaces/queues",
	"sbt":  "Microsoft.ServiceBus/namespaces/topics",
	"sbts": "Microsoft.ServiceBus/namespaces/topics/subscriptions",

	// --- CAF: Management and governance ---
	"aa":    "Microsoft.Automation/automationAccounts",
	"appi":  "Microsoft.Insights/components",
	"ag":    "Microsoft.Insights/actionGroups",
	"dcr":   "Microsoft.Insights/dataCollectionRules",
	"apr":   "Microsoft.AlertsManagement/actionRules",
	"dce":   "Microsoft.Insights/dataCollectionEndpoints",
	"script": "Microsoft.Resources/deploymentScripts",
	"log":   "Microsoft.OperationalInsights/workspaces",
	"pack":  "Microsoft.OperationalInsights/querypacks",
	"mg":    "Microsoft.Management/managementGroups",
	"pview": "Microsoft.Purview/accounts",
	"ts":    "Microsoft.Resources/templateSpecs",

	// --- CAF: Migration ---
	"migr": "Microsoft.Migrate/assessmentProjects",
	"dms":  "Microsoft.DataMigration/services",
	"rsv":  "Microsoft.RecoveryServices/vaults",

	// --- CAF: Networking ---
	"agw":     "Microsoft.Network/applicationGateways",
	"asg":     "Microsoft.Network/applicationSecurityGroups",
	"cmt":     "Microsoft.Mission/communities",
	"ce":      "Microsoft.Mission/communities/communityEndpoints",
	"dh":      "Microsoft.Mission/communities/dedicatedHubs",
	"th":      "Microsoft.Mission/communities/transitHubs",
	"ve":      "Microsoft.Mission/virtualEnclaves",
	"ee":      "Microsoft.Mission/virtualEnclaves/enclaveEndpoints",
	"ec":      "Microsoft.Mission/enclaveConnections",
	"wl":      "Microsoft.Mission/virtualEnclaves/workloads",
	"cdnp":    "Microsoft.Cdn/profiles",
	"cdne":    "Microsoft.Cdn/profiles/endpoints",
	"con":     "Microsoft.Network/connections",
	"dnsfrs":  "Microsoft.Network/dnsForwardingRulesets",
	"dnspr":   "Microsoft.Network/dnsResolvers",
	"in":      "Microsoft.Network/dnsResolvers/inboundEndpoints",
	"out":     "Microsoft.Network/dnsResolvers/outboundEndpoints",
	"afw":     "Microsoft.Network/azureFirewalls",
	"afwp":    "Microsoft.Network/firewallPolicies",
	"erc":     "Microsoft.Network/expressRouteCircuits",
	"erd":     "Microsoft.Network/expressRoutePorts",
	"ergw":    "Microsoft.Network/virtualNetworkGateways",
	"afd":     "Microsoft.Cdn/profiles",
	"afdclassic": "Microsoft.Network/frontDoors",
	"fde":     "Microsoft.Cdn/profiles/afdEndpoints",
	"fdfp":    "Microsoft.Network/frontdoorWebApplicationFirewallPolicies",
	"ipg":     "Microsoft.Network/ipGroups",
	"lbi":     "Microsoft.Network/loadBalancers",
	"lbe":     "Microsoft.Network/loadBalancers",
	"rule":    "Microsoft.Network/loadBalancers/inboundNatRules",
	"lgw":     "Microsoft.Network/localNetworkGateways",
	"ng":      "Microsoft.Network/natGateways",
	"nsp":     "Microsoft.Network/networkSecurityPerimeters",
	"nsgsr":   "Microsoft.Network/networkSecurityGroups/securityRules",
	"nw":      "Microsoft.Network/networkWatchers",
	"pl":      "Microsoft.Network/privateLinkServices",
	"pep":     "Microsoft.Network/privateEndpoints",
	"ippre":   "Microsoft.Network/publicIPPrefixes",
	"rf":      "Microsoft.Network/routeFilters",
	"rtserv":  "Microsoft.Network/virtualHubs",
	"rt":      "Microsoft.Network/routeTables",
	"se":      "Microsoft.Network/serviceEndPointPolicies",
	"traf":    "Microsoft.Network/trafficManagerProfiles",
	"udr":     "Microsoft.Network/routeTables/routes",
	"vgw":     "Microsoft.Network/virtualNetworkGateways",
	"vnm":     "Microsoft.Network/networkManagers",
	"peer":    "Microsoft.Network/virtualNetworks/virtualNetworkPeerings",
	"snet":    "Microsoft.Network/virtualNetworks/subnets",
	"vwan":    "Microsoft.Network/virtualWans",
	"vhub":    "Microsoft.Network/virtualHubs",

	// --- CAF: Security ---
	"bas":    "Microsoft.Network/bastionHosts",
	"kv":     "Microsoft.KeyVault/vaults",
	"kvmhsm": "Microsoft.KeyVault/managedHSMs",
	"id":     "Microsoft.ManagedIdentity/userAssignedIdentities",
	"sshkey": "Microsoft.Compute/sshPublicKeys",
	"vpng":   "Microsoft.Network/vpnGateways",
	"vcn":    "Microsoft.Network/vpnGateways/vpnConnections",
	"vst":    "Microsoft.Network/vpnGateways/vpnSites",
	"waf":    "Microsoft.Network/firewallPolicies",
	"wafrg":  "Microsoft.Network/firewallPolicies/ruleGroups",

	// --- CAF: Storage ---
	"rgd":    "Microsoft.DataProtection/resourceGuards",
	"bvault": "Microsoft.DataProtection/backupVaults",
	"bkpol":  "Microsoft.DataProtection/backupVaults/backupPolicies",
	"share":  "Microsoft.Storage/storageAccounts/fileServices/shares",
	"st":     "Microsoft.Storage/storageAccounts",
	"sss":    "Microsoft.StorageSync/storageSyncServices",

	// --- CAF: Virtual desktop infrastructure ---
	"vdpool":    "Microsoft.DesktopVirtualization/hostPools",
	"vdag":      "Microsoft.DesktopVirtualization/applicationGroups",
	"vdws":      "Microsoft.DesktopVirtualization/workspaces",
	"vdscaling": "Microsoft.DesktopVirtualization/scalingPlans",
}

func (p *Provider) ResolveResourceType(ctx context.Context, kind string) (string, error) {
	lower := strings.ToLower(kind)
	if canonical, ok := resourceTypeAliases[lower]; ok {
		return canonical, nil
	}
	for _, canonical := range resourceTypeAliases {
		if strings.EqualFold(canonical, kind) {
			return canonical, nil
		}
	}
	if strings.Contains(kind, "/") {
		return kind, nil
	}
	return "", fmt.Errorf("unrecognized resource kind %q — use a known alias or the full Azure resource type (e.g. \"Microsoft.Compute/virtualMachines\")", kind)
}
