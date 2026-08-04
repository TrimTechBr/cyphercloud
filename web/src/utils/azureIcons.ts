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
  'microsoft.resources/subscriptions': '#5E5E5E',
  'microsoft.management/managementgroups': '#5E5E5E',

  // No dedicated icon exists yet for any of the entries below (see iconsByType's
  // doc comment) -- these just give the plain gradient-circle fallback a category
  // color instead of the flat default gray, for the resource kinds added when
  // resourceTypeAliases picked up the full CAF abbreviation list.

  // AI + machine learning
  'microsoft.cognitiveservices/accounts': '#A66999',
  'microsoft.machinelearningservices/workspaces': '#A66999',
  'microsoft.search/searchservices': '#A66999',
  'microsoft.botservice/botservices': '#A66999',

  // Analytics and IoT
  'microsoft.databricks/workspaces': '#00ADEF',
  'microsoft.kusto/clusters': '#00ADEF',
  'microsoft.datafactory/factories': '#00ADEF',
  'microsoft.synapse/workspaces': '#00ADEF',
  'microsoft.devices/iothubs': '#00ADEF',
  'microsoft.eventgrid/domains': '#00ADEF',
  'microsoft.eventgrid/namespaces': '#00ADEF',
  'microsoft.eventgrid/systemtopics': '#00ADEF',
  'microsoft.hdinsight/clusters': '#00ADEF',
  'microsoft.fabric/capacities': '#00ADEF',
  'microsoft.powerbidedicated/capacities': '#00ADEF',

  // Compute and web (additional)
  'microsoft.compute/virtualmachinescalesets': '#0078D4',
  'microsoft.compute/availabilitysets': '#0078D4',
  'microsoft.compute/galleries': '#0078D4',
  'microsoft.web/serverfarms': '#7FBA00',
  'microsoft.web/staticsites': '#7FBA00',
  'microsoft.web/hostingenvironments': '#7FBA00',
  'microsoft.batch/batchaccounts': '#0078D4',
  'microsoft.communication/communicationservices': '#7FBA00',

  // Containers (additional)
  'microsoft.app/containerapps': '#326CE5',
  'microsoft.app/managedenvironments': '#326CE5',
  'microsoft.containerinstance/containergroups': '#326CE5',
  'microsoft.servicefabric/clusters': '#326CE5',

  // Databases (additional)
  'microsoft.dbformysql/servers': '#00A4EF',
  'microsoft.dbforpostgresql/flexibleservers': '#00A4EF',
  'microsoft.dbforpostgresql/servergroupsv2': '#00A4EF',
  'microsoft.sql/managedinstances': '#00A4EF',

  // Developer tools / DevOps
  'microsoft.appconfiguration/configurationstores': '#68217A',
  'microsoft.signalrservice/signalr': '#68217A',
  'microsoft.signalrservice/webpubsub': '#68217A',
  'microsoft.dashboard/grafana': '#68217A',
  'microsoft.devopsinfrastructure/pools': '#68217A',

  // Integration (additional)
  'microsoft.logic/workflows': '#EA7100',
  'microsoft.logic/integrationaccounts': '#EA7100',

  // Management and governance (additional)
  'microsoft.automation/automationaccounts': '#5E5E5E',
  'microsoft.purview/accounts': '#5E5E5E',
  'microsoft.resources/deploymentscripts': '#5E5E5E',
  'microsoft.resources/templatespecs': '#5E5E5E',

  // Migration
  'microsoft.migrate/assessmentprojects': '#5E5E5E',
  'microsoft.datamigration/services': '#5E5E5E',
  'microsoft.recoveryservices/vaults': '#5E5E5E',

  // Networking (additional)
  'microsoft.network/applicationsecuritygroups': '#773ADC',
  'microsoft.network/azurefirewalls': '#773ADC',
  'microsoft.network/firewallpolicies': '#773ADC',
  'microsoft.network/expressroutecircuits': '#773ADC',
  'microsoft.network/virtualnetworkgateways': '#773ADC',
  'microsoft.network/localnetworkgateways': '#773ADC',
  'microsoft.network/natgateways': '#773ADC',
  'microsoft.network/networkwatchers': '#773ADC',
  'microsoft.network/privatelinkservices': '#773ADC',
  'microsoft.network/privateendpoints': '#773ADC',
  'microsoft.network/publicipprefixes': '#773ADC',
  'microsoft.network/routetables': '#773ADC',
  'microsoft.network/virtualnetworks/subnets': '#773ADC',
  'microsoft.network/virtualwans': '#773ADC',
  'microsoft.network/virtualhubs': '#773ADC',
  'microsoft.network/networkmanagers': '#773ADC',

  // Security (additional)
  'microsoft.network/bastionhosts': '#FFB900',
  'microsoft.keyvault/managedhsms': '#FFB900',
  'microsoft.compute/sshpublickeys': '#FFB900',
  'microsoft.network/vpngateways': '#FFB900',

  // Storage (additional)
  'microsoft.storagesync/storagesyncservices': '#00BCF2',
  'microsoft.dataprotection/backupvaults': '#00BCF2',
  'microsoft.dataprotection/resourceguards': '#00BCF2',

  // Virtual desktop infrastructure
  'microsoft.desktopvirtualization/hostpools': '#0078D4',
  'microsoft.desktopvirtualization/applicationgroups': '#0078D4',
  'microsoft.desktopvirtualization/workspaces': '#0078D4',
  'microsoft.desktopvirtualization/scalingplans': '#0078D4',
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
