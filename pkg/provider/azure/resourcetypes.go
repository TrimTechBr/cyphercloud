package azure

import (
	"context"
	"fmt"
	"strings"
)

var resourceTypeAliases = map[string]string{
	"vm":              "Microsoft.Compute/virtualMachines",
	"vms":             "Microsoft.Compute/virtualMachines",
	"disk":            "Microsoft.Compute/disks",
	"storage":         "Microsoft.Storage/storageAccounts",
	"storageaccount":  "Microsoft.Storage/storageAccounts",
	"vnet":            "Microsoft.Network/virtualNetworks",
	"subnet":          "Microsoft.Network/virtualNetworks/subnets",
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
	"resourcegroup":   "Microsoft.Resources/subscriptions/resourceGroups",
	"rg":              "Microsoft.Resources/subscriptions/resourceGroups",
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
