# The ASO mutation matrix

What happens to a change after it is made to an Azure Service Operator object:
whether it is applied, refused, or reported as applied while Azure keeps the
old value (BND-502, BND-512). The kinds are stock ASO's (v2.22.0); our manager
is not involved. ack-extensions' `docs/mutation-matrix.md` is the AWS half.
[`immutable-fields.md`](immutable-fields.md) has how ASO decides what is
immutable: only `azureName` and `owner` are, everything else is sent to Azure.

```sh
tests/immutable/matrix.sh                  # dry run: kind and the fake cloud
ONLY=StorageAccount tests/immutable/matrix.sh
```

The live run is `.github/workflows/live-matrix.yml`, started and approved by a
person ([`live-runs.md`](live-runs.md), "The mutation matrix").

## Cases

One representative change per class, one object per kind (a subnet has its own
network). A kind's changes run one after another, each changed back before the
next.

| Class | Meaning |
| --- | --- |
| in-place | Azure changes it on the existing resource |
| create-only (ARM) | the ARM spec marks it `x-ms-mutability: ["create", "read"]` |
| create-only (unmarked) | taken as fixed at creation, though the spec does not mark it: the live run says whether Azure agrees |
| conditional | Azure allows it in some states |
| name | `azureName`, which ASO refuses to change |

## Results

**Live is empty until the first approved run.** The fake column is the dry run:
it shows what ASO does (its webhooks, what it sends, what it reports), **not**
what Azure does. The fake keeps whatever it is sent, except for one refusal the
dry run chooses (`StorageAccount` `location`).

| Kind | Class | Field | ASO on the fake (dry run) | Live: real Azure |
| --- | --- | --- | --- | --- |
| ResourceGroup | in-place | `tags` | applied | |
| ResourceGroup | create-only (unmarked) | `location` | applied | |
| ResourceGroup | name | `azureName` | refused at admission | |
| VirtualNetwork | in-place | `tags` | applied | |
| VirtualNetwork | create-only (unmarked) | `location` | applied | |
| VirtualNetwork | name | `azureName` | refused at admission | |
| VirtualNetworksSubnet | in-place | `privateEndpointNetworkPolicies` | applied | |
| VirtualNetworksSubnet | conditional | `addressPrefix (empty subnet)` | applied | |
| VirtualNetworksSubnet | name | `azureName` | refused at admission | |
| NetworkSecurityGroup | in-place | `tags` | applied | |
| NetworkSecurityGroup | create-only (unmarked) | `location` | applied | |
| NetworkSecurityGroup | name | `azureName` | refused at admission | |
| RouteTable | in-place | `disableBgpRoutePropagation` | applied | |
| RouteTable | create-only (unmarked) | `location` | applied | |
| RouteTable | name | `azureName` | refused at admission | |
| NatGateway | in-place | `idleTimeoutInMinutes` | applied | |
| NatGateway | create-only (unmarked) | `zones` | applied | |
| NatGateway | name | `azureName` | refused at admission | |
| StorageAccount | in-place | `accessTier` | applied | |
| StorageAccount | create-only (unmarked) | `isHnsEnabled` | applied | |
| StorageAccount | conditional | `kind` | applied | |
| StorageAccount | create-only (unmarked) | `location` | not applied, reported | |
| StorageAccount | name | `azureName` | refused at admission | |
| Vault | in-place | `enabledForDeployment` | applied | |
| Vault | create-only (unmarked) | `softDeleteRetentionInDays` | applied | |
| Vault | create-only (unmarked) | `location` | applied | |
| Vault | name | `azureName` | refused at admission | |
| ManagedCluster | in-place | `tags` | applied | |
| ManagedCluster | create-only (ARM) | `location` | applied | |
| ManagedCluster | create-only (unmarked) | `dnsPrefix` | applied | |
| ManagedCluster | name | `azureName` | refused at admission | |
| FlexibleServer | in-place | `backup.backupRetentionDays` | applied | |
| FlexibleServer | create-only (ARM) | `administratorLogin` | applied | |
| FlexibleServer | create-only (ARM) | `location` | applied | |
| FlexibleServer | name | `azureName` | refused at admission | |

## Every writable field

From the ARM specs at `UPSTREAM.md`'s specs commit, for the body of each
kind's PUT, one level into `properties` (`python3 tests/immutable/fields.py`
prints this). ARM's annotations are far from complete: nearly every `location`
is fixed in Azure but only two of these specs say so. "Not marked" is not
"changes in place".

| Kind | Writable fields | Marked create-only by ARM |
| --- | --- | --- |
| ResourceGroup | 3 | - |
| VirtualNetwork | 17 | - |
| VirtualNetworksSubnet | 17 | - |
| NetworkSecurityGroup | 5 | - |
| RouteTable | 5 | - |
| NatGateway | 8 | - |
| StorageAccount | 31 | - |
| Vault (Key Vault) | 17 | - |
| ManagedCluster | 43 | `location` |
| FlexibleServer | 23 | `location`, `administratorLogin`, `availabilityZone`, `pointInTimeUTC`, `sourceServerResourceId` |

**ResourceGroup**, not marked: `location`, `managedBy`, `tags`

**VirtualNetwork**, not marked: `extendedLocation.name`, `extendedLocation.type`, `id`, `location`, `addressSpace`, `bgpCommunities`, `ddosProtectionPlan`, `dhcpOptions`, `enableDdosProtection`, `enableVmProtection`, `encryption`, `flowTimeoutInMinutes`, `ipAllocations`, `privateEndpointVNetPolicies`, `subnets`, `virtualNetworkPeerings`, `tags`

**VirtualNetworksSubnet**, not marked: `id`, `name`, `addressPrefix`, `addressPrefixes`, `applicationGatewayIPConfigurations`, `defaultOutboundAccess`, `delegations`, `ipAllocations`, `natGateway`, `networkSecurityGroup`, `privateEndpointNetworkPolicies`, `privateLinkServiceNetworkPolicies`, `routeTable`, `serviceEndpointPolicies`, `serviceEndpoints`, `sharingScope`, `type`

**NetworkSecurityGroup**, not marked: `id`, `location`, `flushConnection`, `securityRules`, `tags`

**RouteTable**, not marked: `id`, `location`, `disableBgpRoutePropagation`, `routes`, `tags`

**NatGateway**, not marked: `id`, `location`, `idleTimeoutInMinutes`, `publicIpAddresses`, `publicIpPrefixes`, `sku.name`, `tags`, `zones`

**StorageAccount**, not marked: `extendedLocation.name`, `extendedLocation.type`, `identity.type`, `identity.userAssignedIdentities`, `kind`, `location`, `accessTier`, `allowBlobPublicAccess`, `allowCrossTenantReplication`, `allowSharedKeyAccess`, `allowedCopyScope`, `azureFilesIdentityBasedAuthentication`, `customDomain`, `defaultToOAuthAuthentication`, `dnsEndpointType`, `encryption`, `immutableStorageWithVersioning`, `isHnsEnabled`, `isLocalUserEnabled`, `isNfsV3Enabled`, `isSftpEnabled`, `keyPolicy`, `largeFileSharesState`, `minimumTlsVersion`, `networkAcls`, `publicNetworkAccess`, `routingPreference`, `sasPolicy`, `supportsHttpsTrafficOnly`, `sku.name`, `tags`

**Vault (Key Vault)**, not marked: `location`, `accessPolicies`, `createMode`, `enablePurgeProtection`, `enableRbacAuthorization`, `enableSoftDelete`, `enabledForDeployment`, `enabledForDiskEncryption`, `enabledForTemplateDeployment`, `networkAcls`, `provisioningState`, `publicNetworkAccess`, `sku`, `softDeleteRetentionInDays`, `tenantId`, `vaultUri`, `tags`

**ManagedCluster**, not marked: `extendedLocation.name`, `extendedLocation.type`, `identity.delegatedResources`, `identity.type`, `identity.userAssignedIdentities`, `aadProfile`, `addonProfiles`, `agentPoolProfiles`, `apiServerAccessProfile`, `autoScalerProfile`, `autoUpgradeProfile`, `azureMonitorProfile`, `disableLocalAccounts`, `diskEncryptionSetID`, `dnsPrefix`, `enablePodSecurityPolicy`, `enableRBAC`, `fqdnSubdomain`, `httpProxyConfig`, `identityProfile`, `ingressProfile`, `kubernetesVersion`, `linuxProfile`, `metricsProfile`, `networkProfile`, `nodeResourceGroup`, `nodeResourceGroupProfile`, `oidcIssuerProfile`, `podIdentityProfile`, `privateLinkResources`, `publicNetworkAccess`, `securityProfile`, `serviceMeshProfile`, `servicePrincipalProfile`, `storageProfile`, `supportPlan`, `upgradeSettings`, `windowsProfile`, `workloadAutoScalerProfile`, `sku.name`, `sku.tier`, `tags`

**FlexibleServer**, not marked: `identity.principalId`, `identity.type`, `identity.userAssignedIdentities`, `administratorLoginPassword`, `authConfig`, `backup`, `createMode`, `dataEncryption`, `highAvailability`, `maintenanceWindow`, `network`, `replica`, `replicationRole`, `storage`, `version`, `sku.name`, `sku.tier`, `tags`

