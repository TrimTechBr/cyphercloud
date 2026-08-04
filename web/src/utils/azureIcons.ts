// Maps a canonical Azure resource type (exactly as pkg/provider/azure's resourceTypeAliases
// and the QueryShape/Node.Kind the backend sends produce it) to this app's own copy of the
// official Microsoft Azure Architecture Icon for that service, and a category color used as
// the node's background in the graph view. Both keyed by canonical type, not by the several
// possible user-typed aliases (e.g. "vm"/"vms" both resolve to the same canonical type on the
// backend before ever reaching this map) -- see web/public/icons/azure/ for the icon files
// themselves, and pkg/provider/azure/resourcetypes.go for the backend's alias table this must
// stay in sync with.
const iconsByType: Record<string, string> = {
  'microsoft.compute/virtualmachines': 'vm.svg',
  'microsoft.compute/disks': 'disk.svg',
  'microsoft.storage/storageaccounts': 'storage.svg',
  'microsoft.network/virtualnetworks': 'vnet.svg',
  'microsoft.network/networksecuritygroups': 'nsg.svg',
  'microsoft.network/publicipaddresses': 'publicip.svg',
  'microsoft.network/loadbalancers': 'loadbalancer.svg',
  'microsoft.network/networkinterfaces': 'nic.svg',
  'microsoft.containerservice/managedclusters': 'aks.svg',
  'microsoft.sql/servers': 'sql.svg',
  'microsoft.sql/servers/databases': 'sqldb.svg',
  'microsoft.documentdb/databaseaccounts': 'cosmosdb.svg',
  'microsoft.keyvault/vaults': 'keyvault.svg',
  'microsoft.web/sites': 'appservice.svg',
  'microsoft.containerregistry/registries': 'acr.svg',
  'microsoft.insights/components': 'appinsights.svg',
  'microsoft.operationalinsights/workspaces': 'logworkspace.svg',
  'microsoft.cache/redis': 'redis.svg',
  'microsoft.servicebus/namespaces': 'servicebus.svg',
  'microsoft.eventhub/namespaces': 'eventhub.svg',
  'microsoft.apimanagement/service': 'apim.svg',
  'microsoft.cdn/profiles': 'cdn.svg',
  'microsoft.network/trafficmanagerprofiles': 'trafficmanager.svg',
  'microsoft.network/applicationgateways': 'appgateway.svg',
  'microsoft.managedidentity/userassignedidentities': 'managedidentity.svg',
  'microsoft.resources/subscriptions/resourcegroups': 'resourcegroup.svg',
};

const colorsByType: Record<string, string> = {
  'microsoft.compute/virtualmachines': '#0078D4',       // Azure blue (compute)
  'microsoft.compute/disks': '#0078D4',
  'microsoft.storage/storageaccounts': '#00BCF2',       // storage cyan
  'microsoft.network/virtualnetworks': '#773ADC',       // networking purple
  'microsoft.network/networksecuritygroups': '#773ADC',
  'microsoft.network/publicipaddresses': '#773ADC',
  'microsoft.network/loadbalancers': '#773ADC',
  'microsoft.network/networkinterfaces': '#773ADC',
  'microsoft.network/trafficmanagerprofiles': '#773ADC',
  'microsoft.network/applicationgateways': '#773ADC',
  'microsoft.cdn/profiles': '#773ADC',
  'microsoft.containerservice/managedclusters': '#326CE5', // containers/Kubernetes blue
  'microsoft.containerregistry/registries': '#326CE5',
  'microsoft.sql/servers': '#00A4EF',                    // databases light blue
  'microsoft.sql/servers/databases': '#00A4EF',
  'microsoft.documentdb/databaseaccounts': '#00A4EF',
  'microsoft.cache/redis': '#00A4EF',
  'microsoft.keyvault/vaults': '#FFB900',                // security amber
  'microsoft.managedidentity/userassignedidentities': '#FFB900',
  'microsoft.web/sites': '#7FBA00',                      // app services green
  'microsoft.insights/components': '#8661C5',            // monitor violet
  'microsoft.operationalinsights/workspaces': '#8661C5',
  'microsoft.servicebus/namespaces': '#EA7100',          // integration orange
  'microsoft.eventhub/namespaces': '#EA7100',
  'microsoft.apimanagement/service': '#EA7100',
  'microsoft.resources/subscriptions/resourcegroups': '#5E5E5E', // general/management gray
};

const DEFAULT_COLOR = '#aaaaaa';

function normalize(canonicalType: string): string {
  return canonicalType.toLowerCase();
}

export function iconUrlForKind(canonicalType: string): string | null {
  const filename = iconsByType[normalize(canonicalType)];
  return filename ? `/icons/azure/${filename}` : null;
}

export function colorForKind(canonicalType: string): string {
  return colorsByType[normalize(canonicalType)] ?? DEFAULT_COLOR;
}
