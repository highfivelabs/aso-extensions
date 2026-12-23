# aso-extensions

Kubernetes kinds for Azure that
[Azure Service Operator v2](https://github.com/Azure/azure-service-operator)
(ASO) does not have, or has without a field an application needs. They run
on ASO's own reconciler framework and act with the same Azure identity ASO
uses for the same object, so they sit beside an ASO install as if they were
part of it.

Not affiliated with or endorsed by Microsoft.

| Kind | Gap it fills | Upstream |
| --- | --- | --- |
| `dbforpostgresql.azure.hfl.dev/v1` `User` | ASO's PostgreSQL `User` can neither be a Microsoft Entra principal (`aadUser`, which ASO's MySQL `User` has) nor hold privileges on a database (`databasePrivileges`, which ASO's MySQL `User` also has), on a schema (`schemaPrivileges`) or on objects another role creates later (`defaultPrivileges`), nor own a database (`ownedDatabases`; given to a `NOLOGIN` role, `hfl_owner`, rather than orphaned when the user goes) | ASO's PostgreSQL `User`, copied and extended; per-database privileges are ASO issue [#4694](https://github.com/Azure/azure-service-operator/issues/4694), still open; ASO has nothing for schema or default privileges or database ownership |
| `entra.azure.hfl.dev/v1` `DirectoryRoleAssignment` | a Microsoft Entra directory role (a built-in role such as Global Reader, or a custom one) assigned to a user, group or service principal over the directory, an administrative unit or an application: Microsoft Graph's `roleManagement/directory/roleAssignments`, with ASO's Entra conventions (`operatorSpec.creationMode` to adopt or create, the principal by object ID or from a ConfigMap) | ours: ASO's `entra.azure.com` has no directory roles; built on the base reconciler of open pull request [#5821](https://github.com/Azure/azure-service-operator/pull/5821) |
| `sql.azure.hfl.dev/v1` `User` | an Azure SQL database user that is a Microsoft Entra principal (`aadUser`: `CREATE USER ... FROM EXTERNAL PROVIDER`, signed in with the operator's own token), beside ASO's password users (`localUser`) | ASO's Azure SQL `User` with open pull request [#5104](https://github.com/Azure/azure-service-operator/pull/5104) copied and fixed up; moves to ASO's `sql.azure.com` when a release carries it |
| `keyvault.azure.hfl.dev/v1` `VaultSecret` | a Key Vault secret whose value comes from a Kubernetes Secret; ASO has `Vault` and `VaultKey` but declined to manage secrets ([#1894](https://github.com/Azure/azure-service-operator/issues/1894)) | ours, with ASO's `VaultKey` create and delete modes |
| `keyvault.azure.hfl.dev/v1` `VaultCertificate` | a Key Vault certificate imported from a certificate and key in Kubernetes Secrets (cert-manager's `kubernetes.io/tls`); renewals become new versions | ours, with `VaultSecret`'s create and delete modes; ASO has no certificate kind |
| `recoveryservices.azure.hfl.dev/v20260701` `VaultsProtectedItem` | backup turned on for a virtual machine: the VM (ASO's or ours, or an ARM ID) protected in our Recovery Services `Vault` with a `VaultsBackupPolicy`, with the data disks chosen by LUN and the protection state (`Protected`, `BackupsSuspended`, `ProtectionStopped`); the container and item names are derived from the VM. Written by hand because its ARM path runs through a fabric that is no resource (`backupFabrics/Azure`), which ASO's generator cannot own through (`docs/plan.md` c24; ASOQ Q14, builder, 2026-11-15) | ours; ASO has no Recovery Services group (rechecked 2026-11-15) |
| `insights.azure.hfl.dev/v20150501` `ComponentsAnalyticsItem` | a saved Analytics query, function or folder of an Application Insights component (ASO's `Component`), shared (`scope: shared`, the component's `analyticsItems`) or the operator identity's own (`scope: user`, `myanalyticsItems`); an item of the same name already there is adopted. Written by hand because Azure names an item by a query parameter, not a path segment, which no generated kind can model (`docs/plan.md` f96) | ours; ASO exports no child of a component beyond its pricing plan (rechecked 2026-11-29) |
| `storage.azure.hfl.dev/v20260901` `StorageAccountsBlobServicesContainersImmutabilityPolicy` | a blob container's time-based retention (WORM) policy on ASO's `StorageAccountsBlobServicesContainer`: the period and append-write settings, and `locked`, which locks it **irreversibly** (then only a longer period, by Azure's extend; the object of a locked policy is not deleted until it is detached). Written by hand because Azure requires the policy's ETag in `If-Match` on its delete, lock and extend, which ASO's generic reconciler never sends (`docs/plan.md` f96) | ours; ASO exports container immutability only as version-level `immutableStorageWithVersioning` (rechecked 2026-11-29) |
| `recoveryservices.azure.hfl.dev/v20260701` `VaultsProtectionContainer`, `VaultsProtectedFileShare` | Azure file share backup: a storage account (ASO's `StorageAccount` or an ARM ID) registered with our Recovery Services `Vault` (the container's name derived from the account; key-based or managed-identity access; the account's delete lock off by default), and a share (ASO's `StorageAccountsFileServicesShare` or an ARM ID) protected in it with a `VaultsBackupPolicy`, its item name (which Azure assigns) found by an inquiry and recorded. Written by hand: the path runs through `backupFabrics/Azure`, no resource (`docs/plan.md` f97) | ours; ASO has no Recovery Services group (rechecked 2026-11-29) |
| `recoveryservices.azure.hfl.dev/v20260701` `VaultsReplicationNetworkMapping` | a Site Recovery network mapping on our `VaultsReplicationFabric`: the primary virtual network mapped to one in the recovery fabric's region (Azure to Azure; the VMM kinds too), made once and immutable. Written by hand: its path runs through a replication network Azure discovers (`azureNetwork`), no resource (`docs/plan.md` f97) | ours; ASO has no Recovery Services group (rechecked 2026-11-29) |
| `app.azure.hfl.dev/v20250101` `ManagedEnvironmentsDaprComponent`, `ManagedEnvironmentsCertificate`, `ManagedEnvironmentsManagedCertificate` | the children of a Container Apps environment, which ASO's `ManagedEnvironment` has none of; owned by ASO's `ManagedEnvironment`; generated by ASO's own generator from the pinned Microsoft.App 2025-01-01 spec and reconciled by ASO's generic ARM reconciler (`docs/plan.md`, "Generated ARM kinds") | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-09) |
| `web.azure.hfl.dev/v20260715` `SitesSlot`, `SitesHostNameBinding`, `SitesSlotsHostNameBinding`, `Certificate` | App Service deployment slots and custom domains (on the app and on a slot) and certificates, which ASO's `Site` has none of; owned by ASO's `Site` or `ResourceGroup`; generated like the Container Apps kinds | ours; none at ASO's pin or in an open pull request (2026-11-09) |
| `web.azure.hfl.dev/v20260715` `SitesConfigAuthSettingsV2`, `SitesConfigLogs`, `SitesConfigSlotConfigNames`, `SitesBasicPublishingCredentialsPolicyFtp`, `SitesBasicPublishingCredentialsPolicyScm` | an App Service app's config sections as their own objects: authentication (v2), diagnostic logs (a blob or table destination's SAS URL from a Secret), the settings that stay with a slot on a swap; and whether basic (user name and password) FTP and SCM publishing is allowed. Owned by ASO's `Site`; Azure keeps a section as long as the site, so deleting the object leaves it. Generated, with generator patch 0014 (fixed-name resources) | ours; ASO has none of them at its pin, in a release, in `main` or in an open pull request (2026-11-13) |
| `web.azure.hfl.dev/v20260715` `SitesConfigAppSettings`, `SitesConfigConnectionStrings` | an App Service app's (or deployment slot's) app settings and connection strings, the whole set, each value in plain text or from a key of a Kubernetes Secret or ConfigMap, optionally inside a `template` (`AccountKey=$(value)`; never shown in the status). Owned by ASO's `Site` or our `SitesSlot`. Written by hand: Azure writes them with a PUT and reads them only with `POST .../list`, so ASO's generic ARM reconciler cannot. Use one writer per app: leave `siteConfig.appSettings`/`connectionStrings` out of the `Site`. Deleting the object leaves the last values on the app (Azure has no DELETE) | ours; ASO's `Site` takes them only in plain text in `siteConfig`, and no ASO release, `main` or open pull request or issue adds them (2026-11-15) |
| `operationalinsights.azure.hfl.dev/v20250701` `WorkspacesTable`, `WorkspacesSavedSearch`, `WorkspacesLinkedService`, `WorkspacesLinkedStorageAccount`, `WorkspacesDataExport`, `QueryPack`, `QueryPacksQuery` | the children of a Log Analytics workspace (custom tables and their retention and plan, saved searches, linked Automation accounts, linked storage accounts) and query packs with their queries, which ASO's `Workspace` has none of; owned by ASO's `Workspace` or `ResourceGroup` (a query by our pack); generated like the Container Apps kinds | ours; none at ASO's pin or in an open pull request (2026-11-09) |
| `containerservice.azure.hfl.dev/v20260501` `ManagedClustersManagedNamespace`, `ManagedClustersPrivateEndpointConnection`, `Snapshot`; `v20260601` `FleetsManagedNamespace` | AKS managed namespaces (labels, quota, network policy) on a cluster or across a fleet, a cluster's private endpoint connections, and node pool snapshots, which ASO's `ManagedCluster` and `Fleet` have none of; owned by ASO's `ManagedCluster` or `Fleet` (a snapshot by the resource group); generated like the Container Apps kinds | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-10) |
| `kubernetesconfiguration.azure.hfl.dev/v20230501` `SourceControlConfiguration`; `v20241101preview` `PrivateLinkScope`, `PrivateLinkScopesPrivateEndpointConnection` | legacy (Flux v1) GitOps configurations on an AKS or Arc-enabled cluster, their protected settings from a Secret, and the private link scope of Arc-enabled clusters with its endpoint connections, which ASO's `Extension` and `FluxConfiguration` do not cover; generated like the Container Apps kinds | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-10) |
| `insights.azure.hfl.dev/v20160301` `LogProfile`; `v20201120` `WorkbookTemplate` | a subscription's activity log profile (archived to storage or streamed to Event Hubs; owned by the subscription) and Azure Monitor workbook templates, which ASO has neither of; generated like the Container Apps kinds, the log profile with generator patch 0009 | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-10) |
| `insights.azure.hfl.dev/v20210901` `PrivateLinkScope`, `PrivateLinkScopesScopedResource`, `PrivateLinkScopesPrivateEndpointConnection`; `network.azure.hfl.dev/v20250501` `NetworkSecurityPerimeter`, `NetworkSecurityPerimetersProfile`, `NetworkSecurityPerimetersProfilesAccessRule`, `NetworkSecurityPerimetersResourceAssociation`, `NetworkSecurityPerimetersLink`, `NetworkSecurityPerimetersLoggingConfiguration` | an Azure Monitor private link scope with its scoped workspaces and endpoint connections, and a network security perimeter with its profiles, access rules, associations of PaaS resources, links and logging; ASO has none of them; owned by the resource group or by our parent kind; generated like the Container Apps kinds | ours; none at ASO's pin or in an open pull request (2026-11-09) |
| `insights.azure.hfl.dev/v20200301preview` `ComponentsLinkedStorageAccount` | the storage account an Application Insights component's profiler and snapshot debugger write to (the fixed name `ServiceProfiler`), by reference. Owned by ASO's `Component`; generated (the only API version is a preview), with generator patch 0015 | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-13) |
| `managedidentity.azure.hfl.dev/v20241130` `UserAssignedIdentity` | a user-assigned managed identity beside ASO's (2023-01-31), for `isolationScope` (`None`, `Regional`), which ASO's version lacks. Owned by ASO's `ResourceGroup`. The client and principal IDs are in the status (ASO's own kind also writes them to a ConfigMap or Secret; here `operatorSpec.configMapExpressions` does). Generated | ours beside ASO's; ASO's pin, `main`, its release and its open pull requests stop at 2023-01-31 (2026-11-13) |
| `containerregistry.azure.hfl.dev/v20251101` `RegistriesToken`, `RegistriesScopeMap`, `RegistriesCredentialSet`, `RegistriesWebhook`, `RegistriesConnectedRegistry`, `RegistriesPrivateEndpointConnection`; `v20190401` `RegistriesTask` | the repository tokens, scope maps, credential sets (for cache rules), webhooks, connected registries, private endpoint connections and tasks (ACR builds and their triggers) of a container registry, which ASO's `Registry` has none of; owned by ASO's `Registry`; a webhook's URI and headers and a task's tokens and registry credentials come from Secrets; generated like the Container Apps kinds | ours; none at ASO's pin or in an open pull request (2026-11-09) |
| `compute.azure.hfl.dev/v20220301` `VirtualMachinesRunCommand`; `devtestlab.azure.hfl.dev/v20180915` `Schedule`; `maintenance.azure.hfl.dev/v20230401` `MaintenanceConfiguration` | what a virtual machine needs beside the VM: a run command (script, parameters, run-as password from a Secret), the auto-shutdown schedule, and Azure Maintenance configurations; ASO's `VirtualMachine` has none of them; generated like the Container Apps kinds | ours; none at ASO's pin or in an open pull request (2026-11-09) |
| `compute.azure.hfl.dev/v20250401` `VirtualMachine`; `network.azure.hfl.dev/v20260301` `ApplicationGateway` | a virtual machine and an application gateway beside ASO's (2022-03-01, 2022-07-01), for fields ASO's versions lack: the VM's disk controller type (`NVMe`, `SCSI`) and the platform patch schedule's `bypassPlatformSafetyChecksOnUserSchedule`; the gateway's Entra JWT validation configurations, which a routing rule names. Owned by ASO's `ResourceGroup`; the admin password and certificate data from Secrets. Generated | ours beside ASO's; ASO's pin, `main`, its release and its open pull requests stop at those versions (2026-11-13) |
| `recoveryservices.azure.hfl.dev/v20260701` `Vault`, `VaultsBackupPolicy`, `VaultsBackupResourceGuardProxy`, `VaultsPrivateEndpointConnection` | an Azure Backup (Recovery Services) vault and its backup policies, resource guard proxies and private endpoint connections; ASO has no Recovery Services group; backup policies are owned by our vault; generated like the Container Apps kinds. Enabling backup for a VM is the hand-written `VaultsProtectedItem` (above) | ours; none at ASO's pin or in an open pull request (2026-11-09) |
| `management.azure.hfl.dev/v20230401` `ManagementGroup`, `ManagementGroupsSubscription`, `ManagementGroupsSetting` | Azure management groups: the group hierarchy (a group names its parent by object or ARM ID), a subscription's placement in a group, and the tenant's hierarchy settings. Tenant scope: no resource group and no subscription in the ARM ID (`/providers/Microsoft.Management/...`), so the namespace's identity needs rights at the tenant root or on the group. ASO has no management group kind ([#2249](https://github.com/Azure/azure-service-operator/issues/2249)); generated like the Container Apps kinds, with one generator patch for children of a tenant scope resource (`UPSTREAM.md`, 0005) | ours; none at ASO's pin or in an open pull request (2026-11-09). **Fake-only**: tenant scope, never live-tested (`docs/plan.md` §8 Q15) |
| `resources.azure.hfl.dev/v20250401` `TagSet` | the tags of a subscription, resource group or any resource as one object (`Microsoft.Resources/tags/default`): an extension resource owned by an ASO resource or an ARM ID. A `TagSet` replaces all the tags of its scope, so use it on a subscription or on what ASO does not manage; on an ASO resource that carries its own `tags` the two would overwrite each other. ASO has no such kind | ours; none at ASO's pin or in an open pull request (2026-11-09) |
| `authorization.azure.hfl.dev/v20260701` `PolicyDefinition`, `PolicySetDefinition`, `PolicyAssignment`; `authorization.azure.hfl.dev/v20260101preview` `PolicyExemption` | Azure Policy: custom definitions and initiatives (set definitions) kept at a management group or a subscription, assignments and exemptions at a management group, subscription, resource group or resource. Each is an extension resource: its `owner` is our `ManagementGroup`, any ASO resource or an ARM ID, and Azure decides which scopes it accepts. A definition, an assignment's definition and an exemption's assignment are named by object or ARM ID (a built-in definition by its ARM ID); `policyRule`, `metadata` and parameter values are free-form JSON. Generated like the Container Apps kinds, with a generator patch for a resource the spec defines at several scopes (`UPSTREAM.md`, 0006). Exemptions exist only in preview API versions | ours; ASO issues [#4975](https://github.com/Azure/azure-service-operator/issues/4975) and [#2767](https://github.com/Azure/azure-service-operator/issues/2767), open, no pull request (2026-11-09). `PolicyDefinition`, `PolicySetDefinition` (at the sandbox subscription), `PolicyAssignment` and `PolicyExemption` (at the live group) have a live test pending a run, `TestLiveAzurePolicy` (`docs/live-runs.md`, "The subscription roles") |
| `policyinsights.azure.hfl.dev/v20241001` `PolicyRemediation`, `PolicyAttestation` | Azure Policy remediation tasks (deploy or modify what an assignment finds non-compliant) at a management group, subscription, resource group or resource, and attestations (the compliance state of a resource under a `manual` policy) at a subscription, resource group or resource. Extension resources like the policy kinds; each names its assignment by object or ARM ID. The attestation's responsible person is `properties_owner`, since `owner` is the Kubernetes owner. Generated with the same generator patch (0006) | ours; ASO issue [#2767](https://github.com/Azure/azure-service-operator/issues/2767) (remediation), open, no pull request (2026-11-09) |
| `consumption.azure.hfl.dev/v20260601` `Budget`; `costmanagement.azure.hfl.dev/v20260601` `Export` | cost budgets (an amount per month, quarter or year, with up to five notifications to addresses, roles or Monitor action groups at actual or forecast thresholds, and a filter by tags or dimensions) and scheduled cost exports (actual, amortized or FOCUS cost, CSV or Parquet, to a storage account by reference, or by name with a SAS token from a Secret) at a subscription, resource group, management group or billing scope. Extension resources like the policy kinds (owner any ASO resource, our `ManagementGroup` or an ARM ID); generated | ours; no ASO issue or pull request (2026-11-09) |
| `authorization.azure.hfl.dev/v20201001` `RoleEligibilityScheduleRequest`, `RoleAssignmentScheduleRequest`, `RoleManagementPolicyAssignment` | Privileged Identity Management: make a principal eligible for a role at a scope (an Entra ID P2 feature), activate or remove an eligibility or an assignment, and link a role management policy to a scope and role. Extension resources (owner any ASO resource, our `ManagementGroup` or an ARM ID). A built-in role is named by `roleDefinitionReference.wellKnownName` (`Reader`) or any role by ARM ID; the principal by `principalId` or from a ConfigMap. A request's name must be a GUID: an empty `azureName` gets a stable UUID (or a random one, `operatorSpec.namingConvention: random`), recorded in the object when it is first reconciled. A request cannot be deleted in Azure: give it `serviceoperator.azure.com/reconcile-policy: detach-on-delete`, and undo it with another request (`AdminRemove`, `SelfDeactivate`). Generated; the eligibility request's configuration and extension copied from ASO pull request #5638 | ours, copied from open ASO PR [#5638](https://github.com/Azure/azure-service-operator/pull/5638) (head `5d0e686e`, 2026-11-09); the other two generated the same way. **Fake-only** for now: a live identity that may write these may grant itself any role, so the narrow live roles leave them out (`docs/live-runs.md`, "The subscription roles") |
| `network.azure.hfl.dev/v20260301` `VirtualNetworkGatewayConnection`, `LocalNetworkGateway` | site-to-site VPN: the on-premises side (its public IP or FQDN, address space and BGP settings) and a gateway connection (IPsec to a local gateway, `Vnet2Vnet` between two gateways, or ExpressRoute to a circuit peering), with its IPsec policies, traffic selectors, NAT rules and BGP; ASO has the `VirtualNetworkGateway` and neither of these. Owned by a resource group; the gateways are references (ASO's gateway by ARM ID, our local gateway by object); the shared key and an ExpressRoute authorization key come from Secrets; generated | ours; ASO issue [#4486](https://github.com/Azure/azure-service-operator/issues/4486) open, no pull request |
| `network.azure.hfl.dev/v20260301` `ExpressRouteCircuit`, `ExpressRouteCircuitsPeering`, `ExpressRouteCircuitsAuthorization`, `ExpressRouteCircuitsPeeringsConnection`, `ExpressRoutePort`, `ExpressRoutePortsAuthorization`, `ExpressRouteGateway`, `ExpressRouteGatewaysExpressRouteConnection` | ExpressRoute: a circuit through a connectivity provider or on an ExpressRoute Direct port, its private and Microsoft peerings, authorizations for other subscriptions, Global Reach between two circuits' peerings, Direct ports with their authorizations, and ExpressRoute gateways in a Virtual WAN hub (our `VirtualHub` by object, or an ARM ID) with their connections to a circuit's private peering. Owned by a resource group (circuit, port, gateway) or their parent kind; the keys you give (a peering's BGP key, an authorization key you redeem, a partner's activation key) come from Secrets, and the keys Azure makes (a circuit's service key, an authorization's key) are written to the Secret `operatorSpec.secrets` names, never to the status (the manager needs the right to write Secrets for that: `docs/plan.md` §8, question 9); a circuit's PUT keeps its peerings and authorizations, a peering's its Global Reach connections, a gateway's its connections. Generated, with hand-written extensions | ours; ASO issue [#4371](https://github.com/Azure/azure-service-operator/issues/4371) open, no pull request |
| `network.azure.hfl.dev/v20260301` `VirtualWan`, `VirtualHub`, `VirtualHubsHubVirtualNetworkConnection`, `VirtualHubsHubRouteTable`, `VirtualHubsRouteTable`, `VirtualHubsRoutingIntent`, `VirtualHubsBgpConnection`, `VirtualHubsIpConfiguration` | Virtual WAN: a WAN and its hubs, and in a hub its virtual network connections, route tables (a route's next hop, such as a hub connection, by object or ARM ID), routing intent (private or Internet traffic to a firewall), BGP peers and router IP configurations. Owned by a resource group (WAN, hub) or the hub; a hub's PUT keeps its route tables. Generated, with one hand-written extension | ours; no ASO issue or pull request |
| `network.azure.hfl.dev/v20260301` `VpnGateway`, `VpnGatewaysVpnConnection`, `VpnGatewaysNatRule`, `VpnSite`, `VpnServerConfiguration`, `P2sVpnGateway` | Virtual WAN VPN: a site-to-site VPN gateway in a hub (our `VirtualHub` by object, or an ARM ID) with its connections to VPN sites (each link connection's pre-shared key from a Secret, its NAT rules by reference) and NAT rules; VPN sites with their links (the site key from a Secret); point-to-site VPN server configurations (certificate, RADIUS with its secret from a Secret, or Entra ID) and point-to-site gateways that use them. Owned by a resource group or the gateway; a gateway's PUT keeps its connections and NAT rules. Generated, with one hand-written extension | ours; no ASO issue or pull request |
| `network.azure.hfl.dev/v20260301` `NetworkManager`, `NetworkManagerConnection`, `NetworkManagersScopeConnection`, `NetworkManagersNetworkGroup`, `NetworkManagersNetworkGroupsStaticMember` | Azure Virtual Network Manager: a network manager over subscriptions and management groups, the connection a subscription or management group makes to it (owned by the subscription by ARM ID or our `ManagementGroup`; the manager by object or ARM ID), scope connections to another tenant's subscription or management group, network groups and their static members (a virtual network or subnet by ARM ID). Owned by a resource group or the manager; generated | ours; no ASO issue or pull request |
| `network.azure.hfl.dev/v20260301` `NetworkManagersConnectivityConfiguration`, `NetworkManagersSecurityAdminConfiguration`, `NetworkManagersSecurityAdminRuleCollection`, `NetworkManagersSecurityAdminRule`, `NetworkManagersSecurityUserConfiguration`, `NetworkManagersSecurityUserRuleCollection`, `NetworkManagersSecurityUserRule` | Virtual Network Manager configurations: mesh or hub-and-spoke connectivity for network groups (the hub a virtual network or Virtual WAN hub by reference), security admin rules (each either `adminRule`, a custom rule, or `defaultAdminRule`) and security user rules, in rule collections that apply to network groups by reference. Owned by the network manager or their parent; generated | ours; no ASO issue or pull request |
| `security.azure.hfl.dev` `Pricing`, `DefenderForStorageSetting`, `SecurityContact`, `Setting`, `AutoProvisioningSetting`, `WorkspaceSetting`, `AdvancedThreatProtectionSetting`, `ServerVulnerabilityAssessmentsSetting`, `SecurityStandard`, `StandardAssignment`, `CustomRecommendation`, `Automation`, `SecurityConnector`, `SecurityConnectorsDevOpsConfiguration`, `SecurityConnectorsDevOpsAzureDevOpsOrg`, `SecurityConnectorsDevOpsAzureDevOpsProject`, `SecurityConnectorsDevOpsAzureDevOpsRepo` | Microsoft Defender for Cloud: the Defender plans of a subscription, Defender for Storage on a storage account, security contacts, integrations (MCAS, WDATP, Sentinel), auto-provisioning, the workspace Defender reports to, threat protection settings, server vulnerability assessment, security standards with their assignments and custom recommendations, workflow automations, and multicloud/DevOps security connectors with their DevOps configuration and Azure DevOps org/project/repo hierarchy (the org, project and repo have no ARM DELETE: detach on delete); ASO has none; extension resources owned by a subscription's ARM ID or any resource (an automation or connector by a resource group); generated over ten API versions, each resource at its newest (generator patch 0010) | ours; `DefenderForStorageSetting` copied from open ASO PR #5783, the rest in no release, `main` or open pull request (2026-11-11, 2026-11-17). `Pricing` has a live test at the sandbox subscription, pending a run (`TestLiveDefenderPlan`: the Key Vault plan switched and put back) |
| `securityinsights.azure.hfl.dev/v20250901` `OnboardingState`, `AlertRule`, `AlertRulesAction`, `AutomationRule`, `DataConnector`, `DataConnectorDefinition`, `ContentPackage`, `ContentTemplate`, `SecurityMLAnalyticsSetting`, `Watchlist`, `WatchlistsWatchlistItem` | Microsoft Sentinel on a Log Analytics workspace: onboarding, analytics rules (Fusion, Microsoft security incident creation, scheduled) and their playbook actions, automation rules, data connectors and connector definitions, content packages and templates, ML analytics settings, watchlists and their items; ASO has none; extension resources owned by ASO's `Workspace` or its ARM ID, the actions and items by their parent (generator patch 0012) | ours; none in a release, `main` or an open pull request (2026-11-11) |
| `resources.azure.hfl.dev` `TemplateSpec`, `TemplateSpecsVersion`, `DeploymentScript`, `DeploymentStack`, `TemplateDeployment`; `authorization.azure.hfl.dev` `PolicyDefinitionsVersion`, `PolicySetDefinitionsVersion`, `PolicyVariable`, `ResourceManagementPrivateLink`, `PrivateLinkAssociation`; `costmanagement.azure.hfl.dev` `ScheduledAction`; `management.azure.hfl.dev` `ServiceGroup` | the rest of governance: template specs and their versions, deployment scripts (PowerShell or CLI), deployment stacks (at a management group, subscription or resource group), template deployments (one run of a template per change of the spec, at a resource group, subscription, management group or the tenant; guardrails below), policy definition and set definition versions, policy variables, Resource Manager private links and their management group associations, cost scheduled actions (alerts and emailed views), service groups; ASO has none | ours; none in a release, `main` or an open pull request (2026-11-11) |
| `subscription.azure.hfl.dev/v20211001` `SubscriptionTenantPolicy`; `authorization.azure.hfl.dev/v20211201preview` `AccessReviewScheduleDefinition`, `AccessReviewHistoryDefinition`, `AccessReviewScheduleSetting`; `costmanagement.azure.hfl.dev/v20260601` `Setting` | the tenant's policy on subscriptions moving into or out of it (block leaving, block entering, exempted principals; a tenant singleton, never deleted: detach-on-delete); access reviews of Azure role assignments at a subscription or below (schedule definitions with reviewers, recurrence and default decision; history report definitions; the scope's default review settings, never deleted), a definition's GUID name defaulted as a PIM request's; Cost Management tag inheritance at a subscription or billing scope. ASO has none | ours; none in a release, `main` or an open pull request (2026-11-23). `SubscriptionTenantPolicy` is **fake-only**: it changes the whole tenant, so it is never live-tested (`docs/plan.md` §8 Q15). The access review kinds and `Setting` have live tests at the sandbox subscription, pending a run and the role the builder assigns (`docs/live-runs.md`, "The subscription roles") |
| `network.azure.hfl.dev/v20260301` `NetworkWatchersConnectionMonitor`, `ApplicationSecurityGroupsAddressPrefixSet`, `FirewallPoliciesRuleCollectionGroupDraft` | Network Watcher connection monitors (reachability and latency tests between endpoints such as a VM, a subnet or an address, written to a Log Analytics workspace), address prefix sets of an application security group (CIDRs an NSG rule can name through the group), and a firewall rule collection group's draft (rules staged before the policy's draft is deployed); owned by ASO's `NetworkWatcher`, `ApplicationSecurityGroup` and `FirewallPoliciesRuleCollectionGroup`. ASO has none | ours; none in a release, `main` or an open pull request (2026-11-23); not live-tested |
| `network.azure.hfl.dev/v20260301` `VirtualNetworkTap`, `NetworkInterfacesTapConfiguration` | virtual network TAP: a TAP that mirrors a NIC's traffic, over VXLAN, to a collector NIC's IP configuration or an internal load balancer's frontend IP configuration (by ARM ID), and the tap configuration on ASO's `NetworkInterface` that sends that NIC's traffic to it (the TAP by object or ARM ID). Owned by ASO's `ResourceGroup` and `NetworkInterface`; generated | ours; none in a release, `main` or an open pull request (2026-11-24); `TestLiveVirtualNetworkTap` pending |
| `network.azure.hfl.dev/v20260301` `NetworkProfile` | network profiles: the container network interface configurations (an IP configuration on a subnet, ASO's `VirtualNetworksSubnet` by object or an ARM ID) that an Azure Container Instances container group in a virtual network names, as older templates and Terraform's `azurerm_network_profile` do. Owned by ASO's `ResourceGroup`; generated | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-28) |
| `netapp.azure.hfl.dev/v20260801` `NetAppAccount`, `NetAppAccountsCapacityPool`, `NetAppAccountsCapacityPoolsVolume`, `NetAppAccountsCapacityPoolsVolumesSnapshot`, `NetAppAccountsCapacityPoolsVolumesSubvolume`, `NetAppAccountsCapacityPoolsVolumesVolumeQuotaRule`, `NetAppAccountsCapacityPoolsVolumesBucket`, `NetAppAccountsSnapshotPolicy`, `NetAppAccountsBackupPolicy`, `NetAppAccountsBackupVault`, `NetAppAccountsBackupVaultsBackup`, `NetAppAccountsVolumeGroup` | Azure NetApp Files: an account (Active Directory connections, their password from a Secret; customer-managed key encryption), capacity pools, volumes on a delegated subnet (by reference) with their snapshots, subvolumes, quota rules and object REST buckets, snapshot and backup policies, backup vaults and backups, and application volume groups. Owned by ASO's `ResourceGroup`, then by each other; generated. Not here: a pool's caches | ours; ASO has no `netapp` group (2026-11-28) |
| `operationalinsights.azure.hfl.dev/v20250701` `WorkspacesSummaryLog`; `security.azure.hfl.dev/v20190101preview` `AlertsSuppressionRule`, `v20220101preview` `GovernanceRule` | Log Analytics summary rules (a scheduled KQL aggregation into a destination table, owned by ASO's `Workspace`); Defender for Cloud alert suppression rules (a subscription's) and governance rules (owners and due dates for recommendations at a subscription, management group or security connector; a rule's GUID key defaulted as a PIM request's). ASO has none | ours; none in a release, `main` or an open pull request (2026-11-23). Live tests written, pending a run: `WorkspacesSummaryLog` in the live group, the two Defender rules at the sandbox subscription (`docs/live-runs.md`, "The subscription roles") |
| `securityinsights.azure.hfl.dev/v20250901` `ContentMetadata`, `SourceControl`; `v20251001preview` `Setting`, `WorkspaceManagerConfiguration`, `WorkspaceManagerGroup`, `WorkspaceManagerMember`, `WorkspaceManagerAssignment` | more of a Sentinel workspace's configuration: content metadata (how content deployed as code is tied to its solution), repository connections content is deployed from (credentials from Secrets; never deleted: detach-on-delete), the Anomalies, Entity Analytics, EyesOn and UEBA settings, and the workspace manager (a central workspace publishing content to member workspaces). Extension resources on ASO's `Workspace`. ASO has none | ours; none in a release, `main` or an open pull request (2026-11-23); not live-tested |
| `security.azure.hfl.dev/v20250504` `AssessmentMetadata`, `Assessment`; `v20260101` `PrivateLink`, `PrivateLinksPrivateEndpointConnection`; `v20260401preview` `SqlVulnerabilityAssessment`, `SqlVulnerabilityAssessmentsBaselineRule` | Defender for Cloud custom assessments (a subscription's recommendation definition, its GUID key defaulted, and resources' results against it), Defender private links and their endpoint connections, and Defender for SQL vulnerability assessment (express configuration) with baseline rules. ASO has none | ours; none in a release, `main` or an open pull request (2026-11-23); not live-tested |
| `security.azure.hfl.dev/v20260801` `DataScanner`; `v20231115` `ApiCollection`; `v20230101preview` `PricingsSecurityOperator`; `v20200101` `ServerVulnerabilityAssessment`; `v20230215preview` `SensitivitySetting`; `v20260916preview` `ServiceEntitlementSetting`; `v20260901preview` `ServiceEntitlement`; `v20220701preview` `Application`; `v20210801preview` `Standard`, `Assignment`; `v20260701` `BatchPricing`; `v20220101preview` `AssessmentsGovernanceAssignment`; `v20170801preview` `InformationProtectionPolicy`, `IotSecuritySolution`, `DeviceSecurityGroup` | the rest of Defender for Cloud's resources: data scanners, Defender for APIs' API collections, a plan's security operators, a machine's built-in vulnerability scanner, the tenant's sensitivity settings, service entitlements, applications, the earlier custom standards and their assignments, batch pricings, a recommendation's governance assignment, information protection policies, and Defender for IoT's security solutions and device security groups (rules as JSON). Generated; ASO has none (docs/plan.md f94) | ours; none in a release, `main` or an open pull request (2026-11-29); not live-tested |
| `securityinsights.azure.hfl.dev/v20250901` `Incident`, `IncidentsComment`, `IncidentsRelation`, `IncidentsTask`, `Bookmark`; `v20251001preview` `EntityQuery`, `Hunt`, `HuntsRelation`, `HuntsComment`, `FileImport`; `v20190101preview` `Case`, `CasesComment`, `CasesRelation` | Sentinel incidents with their comments, relations and tasks, bookmarks, custom entity queries, hunts with their relations and comments, threat intelligence file imports, and the earlier cases. An incident's, hunt's or case's assignee is not in the kind (docs/plan.md f94). Generated; ASO has none | ours; none in a release, `main` or an open pull request (2026-11-29); not live-tested |
| `security.azure.hfl.dev/v20200101` `JitNetworkAccessPolicy`; `securityinsights.azure.hfl.dev/v20250901` `ThreatIntelligenceIndicator` | Defender for Cloud just-in-time VM access policies (their Defender location in `operatorSpec.location`) and Sentinel threat intelligence indicators, both under a path pair that is no resource (generator patch 0040; docs/plan.md f95). Generated; ASO has none | ours; none in a release, `main` or an open pull request (2026-11-29); not live-tested |
| `documentdb.azure.hfl.dev/v20260315` `DatabaseAccountsCassandraRoleDefinition`, `...CassandraRoleAssignment`, `...GremlinRoleDefinition`, `...GremlinRoleAssignment`, `...MongoMIRoleDefinition`, `...MongoMIRoleAssignment`, `...TableRoleDefinition`, `...TableRoleAssignment` | Cosmos DB data-plane role definitions and assignments for the Cassandra, Gremlin, MongoDB (Entra) and Table APIs, as ASO's `SqlRoleAssignment` is for the SQL API; owned by ASO's `DatabaseAccount`; a GUID name defaulted as ASO's webhook does; a principal ID from a ConfigMap. ASO has none | ours; none in a release, `main` or an open pull request (2026-11-23); not live-tested |
| `compute.azure.hfl.dev/v20260303` `Gallery`, `GalleriesImage`, `GalleriesImagesVersion`, `GalleriesApplication`, `GalleriesApplicationsVersion`; `v20250401` `SshPublicKey`, `ProximityPlacementGroup`, `HostGroup`, `HostGroupsHost` | Azure Compute Gallery (galleries, image definitions and versions from a managed image, VM or disk, VM applications and their versions) and SSH public keys, proximity placement groups and dedicated host groups with their hosts, in a resource group. ASO has none | ours; none in a release, `main` or an open pull request (2026-11-23); not live-tested |
| `compute.azure.hfl.dev/v20250401` `RestorePointCollection`, `RestorePointCollectionsRestorePoint`; `v20260303` `GalleriesScript`, `GalleriesScriptsVersion`, `GalleriesInVMAccessControlProfile`, `GalleriesInVMAccessControlProfilesVersion` | restore point collections of a virtual machine (ASO's or ours, by object or ARM ID) and their crash-, file-system- or application-consistent restore points; a gallery's scripts and their versions, and its in-VM access control profiles (the metadata security protocol's rules for IMDS and WireServer) and their versions. Generated | ours; none in a release, `main` or an open pull request (2026-11-23); `TestLiveRestorePoints` pending |
| `dbforpostgresql.azure.hfl.dev/v20221108` `ServerGroupsv2`, `ServerGroupsv2CoordinatorConfiguration`, `ServerGroupsv2NodeConfiguration`, `ServerGroupsv2FirewallRule`, `ServerGroupsv2Role`, `ServerGroupsv2PrivateEndpointConnection` | Azure Cosmos DB for PostgreSQL (Citus) clusters: the cluster (single node or a coordinator with workers, high availability, a maintenance window; the administrator password from a Secret; a read replica or a point-in-time restore of another cluster, by object or ARM ID), server parameters on the coordinator and on the workers, firewall rules, roles (the password from a Secret) and approval of private endpoint connections. Owned by ASO's `ResourceGroup` and each other; generated from the 2022-11-08 spec. The configurations stay with the cluster when their object is deleted | ours; ASO has no Cosmos DB for PostgreSQL kind, on `main` or in an open pull request (2026-11-23); `TestLiveCosmosPostgres` pending |
| `documentdb.azure.hfl.dev/v20260315` `Fleet`, `FleetsFleetspace`, `FleetsFleetspacesFleetspaceAccount`; `v20260601` `MongoClustersUser` | Azure Cosmos DB fleets (a fleet, its fleetspaces with a service tier, data regions and a shared throughput pool, and the Cosmos DB accounts each pools, ASO's `DatabaseAccount` by object or ARM ID) and the Microsoft Entra users of a MongoDB vCore cluster (a user or service principal by object ID, with its database roles). Owned by ASO's `ResourceGroup` and `MongoCluster` and each other; generated | ours; ASO exports no fleet and no cluster user, on `main` or in an open pull request (2026-11-23); `TestLiveCosmosFleet` pending |
| `storage.azure.hfl.dev/v20260601` `StorageAccountsDataShare`, `StorageAccountsConnector`, `StorageAccountsAdvancedPlatformMetric`, `ContextCache`, `ContextCachesContextCacheContainer`; `v20260901` `StorageAccountsBlobAccessPointConfiguration` | a storage account's data shares (folders or blobs shared read-only to managed identities) and connectors to another account's share (as a user-assigned identity), the container-level capacity metrics rule, blob access points to S3-compatible and NAS stores (the secret access key from a Secret), and context caches for AI model prompts with their containers. Owned by ASO's `StorageAccount` (a context cache by a resource group); generated | ours; ASO's `storage.yaml` exports none of these, on `main` or in an open pull request (2026-11-23); `TestLiveStorageDataShare` pending |
| `app.azure.hfl.dev/v20260701` `SandboxGroup`, `SandboxGroupsVnetConnection`, `Agent`, `AgentsConnector` | Container Apps sandbox groups (linked to a Container Apps environment, ASO's by object or an ARM ID) with their network connections to a subnet, and Azure SRE Agent agents (action mode and access level, identities, network and sandbox egress, incident management, the connection key and Application Insights connection string from Secrets) with their data connectors (the data source from a Secret). Owned by ASO's `ResourceGroup` and each other; generated | ours; ASO's `app.yaml` exports none of these, on `main` or in an open pull request (2026-11-23); `TestLiveSandboxGroup` pending |
| `recoveryservices.azure.hfl.dev/v20260701` `VaultsBackupConfig`, `VaultsBackupStorageConfig`, `VaultsBackupEncryptionConfig` | a Recovery Services vault's backup settings: soft delete (always on, retention) and enhanced security, storage redundancy and cross-region restore, and encryption with a customer-managed key. Owned by our `Vault`; generated. Azure cannot delete them: they take `serviceoperator.azure.com/reconcile-policy: detach-on-delete` and go with the vault | ours; ASO has no Recovery Services kinds (2026-11-23); `TestLiveVaultSettings` pending |
| `devtestlab.azure.hfl.dev/v20180915` `Lab`, `LabsVirtualNetwork`, `LabsSchedule`, `LabsNotificationChannel`, `LabsArtifactSource`, `LabsCost`, `LabsCustomImage`, `LabsFormula`, `LabsServiceRunner`, `LabsUser`, `LabsUsersDisk`, `LabsUsersEnvironment`, `LabsUsersSecret`, `LabsUsersServiceFabric`, `LabsUsersServicefabricsSchedule`, `LabsVirtualMachine`, `LabsVirtualmachinesSchedule` | Azure DevTest Labs: a lab with its virtual networks (a virtual network and its subnets by reference), shutdown and auto-start schedules, notification channels, artifact sources (the repository token from a Secret), cost target, custom images and formulas; its users with their disks, environments, secrets (from Secrets) and Service Fabric clusters; and its VMs (the password or SSH key from a Secret, the lab network by object) with their shutdown schedules. Owned by ASO's `ResourceGroup` and each other; generated. The cost target has no DELETE: it takes `serviceoperator.azure.com/reconcile-policy: detach-on-delete` and goes with the lab | ours; ASO has no DevTest Labs kinds (2026-11-23); `TestLiveDevTestLab` pending |
| `recoveryservices.azure.hfl.dev/v20260701` `VaultsReplicationFabric`, `VaultsReplicationProtectionContainer`, `VaultsReplicationProtectionContainerMapping`, `VaultsReplicationPolicy`, `VaultsReplicationProtectedItem`, `VaultsReplicationMigrationItem`, `VaultsReplicationProtectionCluster`, `VaultsReplicationRecoveryServicesProvider`, `VaultsReplicationvCenter`, `VaultsReplicationRecoveryPlan`, `VaultsReplicationAlertSetting`, `VaultsReplicationVaultSetting`, `VaultsReplicationProtectionIntent` | Azure Site Recovery in a Recovery Services vault: fabrics (an Azure region, or a VMware or physical site), protection containers and their mappings, replication policies, replicated VMs (Azure to Azure and the on-premises scenarios: the VM, recovery container, resource group, network and disks by reference), migration items, protection clusters, recovery plans, registered providers and vCenters, and the vault's replication alert and vault settings. Owned by our `Vault` and each other; generated. Containers, alert settings, vault settings and protection intents have no DELETE: they take `serviceoperator.azure.com/reconcile-policy: detach-on-delete` | ours; ASO has no Recovery Services kinds (2026-11-23); `TestLiveSiteRecovery` pending |
| `web.azure.hfl.dev/v20260715` `SitesCertificate`, `SitesSlotsCertificate`, `SitesSlotsSourcecontrol`, `SitesVirtualNetworkConnectionsGateway`, `SitesSlotsVirtualNetworkConnectionsGateway`, `StaticSitesBasicAuth`, `AiGateway`, `KubeEnvironment` | certificates scoped to an app or slot (a PFX and password from Secrets, or a Key Vault secret), a slot's source control, the gateway of an app's or slot's gateway-required virtual network integration, a static web app's password protection (from a Secret), App Service AI gateways, and Kubernetes environments for App Service on Azure Arc. Owned by ASO's `Site` and `ResourceGroup`, our `SitesSlot`, `SitesVirtualNetworkConnection` and `StaticSite`; generated. The gateways and basic authentication have no DELETE: they take `serviceoperator.azure.com/reconcile-policy: detach-on-delete` | ours; ASO's `web.yaml` exports none of these (2026-11-23); `TestLiveStaticSiteBasicAuth` pending |
| `web.azure.hfl.dev/v20160601` `ApiConnection`, `CustomApi`, `ConnectionGateway` | Logic Apps API connections (to a managed API by ARM ID or to a `CustomApi`; the parameter values, the credentials, from a Secret and never in the status), custom APIs (custom connectors from an OpenAPI document or URL or a WSDL; an OAuth client secret from a Secret) and on-premises data gateway resources (on a gateway installation, by ARM ID). Owned by ASO's `ResourceGroup`; generated. OAuth consent is a person's sign-in, not modelled | ours; ASO has no Logic Apps connection kinds, on `main` or in an open pull request (2026-11-23); `TestLiveLogicAppsConnections` pending |
| `insights.azure.hfl.dev/v20180501preview` `ComponentsProactiveDetectionConfig` | an Application Insights component's smart detection rules: each rule Application Insights defines turned on or off, with or without mail to the subscription's owners and custom recipients. Owned by ASO's `Component`; generated, from the preview version (the stable 2015-05-01 spec is not resource-shaped for the generator; `docs/plan.md` f57). Azure cannot delete a rule: it takes `serviceoperator.azure.com/reconcile-policy: detach-on-delete` | ours; ASO has no smart detection rule kind (2026-11-24); `TestLiveSmartDetectionRule` pending |
| `alertsmanagement.azure.hfl.dev/v20210808` `ActionRule` | Azure Monitor alert processing rules: on their scopes (subscriptions, resource groups or resources), for the alerts their conditions match and on a schedule, add action groups (by object or ARM ID) or suppress notifications. Owned by ASO's `ResourceGroup`; generated | ours; ASO's `alertsmanagement` group has Prometheus rule groups and smart detector alert rules only (2026-11-24); `TestLiveAlertProcessingRule` pending |
| `servicebus.azure.hfl.dev/v20260101` `NamespacesNetworkRuleSet`, `NamespacesPrivateEndpointConnection`, `NamespacesDisasterRecoveryConfig` | a Service Bus namespace's network rule set (IP and virtual network rules, the default action, public network access, trusted services; Azure has no DELETE for it, so deleting the object leaves the rules until the namespace goes), the approval of its private endpoint connections, and its geo-disaster recovery alias (the partner namespace by object or ARM ID). Owned by ASO's `Namespace`; generated | ours; ASO's `servicebus` group has the namespace, queues, topics, subscriptions, rules and authorization rules only (2026-11-24); `TestLiveServiceBusNetworkRuleSet` pending |
| `eventhub.azure.hfl.dev/v20260101` `NamespacesNetworkRuleSet`, `NamespacesPrivateEndpointConnection`, `NamespacesApplicationGroup`, `NamespacesSchemaGroup`, `NamespacesDisasterRecoveryConfig`, `Cluster` | an Event Hubs namespace's network rule set (left in Azure when the object goes, as Service Bus's), the approval of its private endpoint connections, application groups (throttling policies per SAS or Entra client), schema groups (the schema registry) and geo-disaster recovery alias (the partner by object or ARM ID); and dedicated Event Hubs clusters. Owned by ASO's `Namespace` and `ResourceGroup`; generated | ours; ASO's `eventhub` group has the namespace, event hubs, consumer groups and authorization rules only (2026-11-24); `TestLiveEventHubsNamespaceChildren` pending |
| `eventgrid.azure.hfl.dev/v20250215` `SystemTopic`, `SystemTopicsEventSubscription`, `NamespacesTopicsEventSubscription`, `NamespacesClient`, `NamespacesClientGroup`, `NamespacesTopicSpace`, `NamespacesPermissionBinding`, `NamespacesCaCertificate`, `PartnerRegistration`, `PartnerNamespace`, `PartnerNamespacesChannel`, `PartnerConfiguration`, `PartnerTopic`, `PartnerTopicsEventSubscription` | Event Grid system topics (the events an Azure resource publishes, the source by object or ARM ID) and their event subscriptions (to event hubs, queues, Service Bus, functions, hybrid connections, namespace topics or webhooks, a webhook's URL from a Secret), a namespace topic's queue or push subscriptions, and the MQTT broker's clients, client groups, topic spaces, permission bindings and CA certificates; partner events: a SaaS partner's registration, partner namespace and channels, and a subscriber's partner configuration, partner topics and their subscriptions. Owned by ASO's `ResourceGroup`, `Namespace` and `NamespaceTopic` and our `SystemTopic`, `PartnerNamespace` and `PartnerTopic`; generated | ours; ASO's `eventgrid` group has topics, domains, domain topics, namespaces, namespace topics and the extension `EventSubscription` (which covers a topic's or domain's subscriptions) (2026-11-24); `TestLiveEventGridSystemTopic`, `TestLiveEventGridPartnerConfiguration` pending |
| `apimanagement.azure.hfl.dev/v20240501` `ApiOperation`, `ApiOperationPolicy`, `ApiOperationTag`, `ApiSchema`, `ApiTagDescription`, `ApiTag`, `ProductTag`, `Tag`, `GlobalSchema`, `IdentityProvider`, `OpenIdConnectProvider`, `AuthorizationServer`, `Cache`, `ApiResolver`, `ApiResolverPolicy`, `ApiRelease`, `ApiWiki`, `ProductWiki`, `Documentation`, `TagApiLink`, `TagOperationLink`, `TagProductLink`, `ProductApiLink`, `ProductGroupLink`, `PolicyRestriction`, `PrivateEndpointConnection`, `Gateway`, `GatewayConfigConnection`, `Workspace` and 27 `Workspace...` kinds (APIs, their operations, policies, releases, schemas and diagnostics, version sets, backends, certificates, diagnostics, groups and their users, loggers, named values, policies, policy fragments, products and their links and policies, schemas, subscriptions, tags and their links) | API Management: an API's operations (method, URL template and its parameters, requests and responses) with their policies and tags, an API's schemas, tag descriptions and tags, a product's tags; the service's tags, global schemas, developer portal identity providers, OpenID Connect providers, OAuth 2.0 authorization servers and external caches (client secrets, passwords and connection strings from Secrets); a GraphQL API's resolvers and their policies, an API's releases and wiki, documentations; the links made from a tag's side and a product's (by object or ARM ID); policy restrictions and private endpoint connections; the v2 workspace gateways (in a resource group) and their configuration connections to a workspace; workspaces (a Premium service's) and their children, the service's own contracts scoped to a team (logger credentials and subscription keys from Secrets). Owned by ASO's `Service`, `Api` and `Product`, a resource group, and our `ApiOperation`, `ApiResolver`, `Tag`, `Gateway` and `Workspace` kinds; generated | ours; ASO's `apimanagement` group has the service, APIs, products, policies, backends, loggers, diagnostics and the rest, no operation, resolver, link, v2 gateway or workspace (2026-11-24); `TestLiveAPIManagementOperation`, `TestLiveAPIManagementLinks` pending |
| `dbformysql.azure.hfl.dev/v20241230` `FlexibleServersAdvancedThreatProtectionSetting`, `FlexibleServersPrivateEndpointConnection` | a MySQL flexible server's Microsoft Defender setting (advanced threat protection on or off; Azure has no DELETE for it, so deleting the object leaves it until the server goes) and the approval of its private endpoint connections. Owned by ASO's `FlexibleServer`; generated | ours; ASO's `dbformysql` group has the server, its administrators, configurations, databases and firewall rules (2026-11-24); not live-tested (a server takes minutes to make) |
| `containerinstance.azure.hfl.dev/v20260701` `ContainerGroupProfile`, `NGroup`, `SandboxGroup` | Azure Container Instances container group profiles (a container group's definition as a template: containers, init containers, volumes, registry credentials, networking, diagnostics; secure environment values, registry passwords, storage keys and secret volumes from Secrets), NGroups (container groups made from profiles, by object or ARM ID, kept at a desired count, behind load balancer or gateway pools) and sandbox groups. Owned by ASO's `ResourceGroup`; generated | ours; ASO's `containerinstance` group has `ContainerGroup` (2021-10-01) only (2026-11-24); `TestLiveContainerGroupProfile` pending |
| `signalrservice.azure.hfl.dev/v20240301` `WebPubSub`, `WebPubSubHub`, `WebPubSubReplica`, `WebPubSubCustomDomain`, `WebPubSubCustomCertificate`, `WebPubSubSharedPrivateLinkResource`, `WebPubSubReplicasSharedPrivateLinkResource`, `WebPubSubPrivateEndpointConnection`, `SignalRSharedPrivateLinkResource`, `SignalRReplicasSharedPrivateLinkResource`, `SignalRPrivateEndpointConnection` | Azure Web PubSub services (including Socket.IO) with their hubs (event handlers and listeners), replicas, custom domains and Key Vault certificates, shared private links and private endpoint connections; and a SignalR service's shared private links (its own and its replicas') and private endpoint connections. A replica's shared private links have no DELETE and are left when the object goes. Owned by ASO's `ResourceGroup`, `SignalR` and `Replica` and our `WebPubSub` and `WebPubSubReplica`; generated. A Web PubSub service's access keys are not exported to a Secret | ours; ASO's `signalrservice` group has `SignalR` and its replicas, custom domains and certificates only (2026-11-24); `TestLiveWebPubSubHub` pending |
| `kusto.azure.hfl.dev/v20250214` `ClustersAttachedDatabaseConfiguration`, `ClustersManagedPrivateEndpoint`, `ClustersPrivateEndpointConnection`, `ClustersSandboxCustomImage`, `ClustersDatabasesScript` | Azure Data Explorer: a cluster's follower databases (a leader cluster by object or ARM ID, with table-level sharing), managed private endpoints, private endpoint connections and Python or R sandbox images, and a database's KQL scripts (inline from a Secret, or by URL with its SAS token from a Secret). Owned by ASO's `Cluster` and `Database`; generated | ours; ASO's `kusto` group has the cluster, databases, data connections and principal assignments (2026-11-24); not live-tested (a cluster bills by the hour and takes long to make) |
| `dataprotection.azure.hfl.dev/v20260701` `ResourceGuard`, `BackupVaultsBackupResourceGuardProxy` | multi-user authorization for backup: resource guards (the critical operations of a backup vault or a Recovery Services vault that need a second person's approval) and a backup vault's guard proxy (the guard by object or ARM ID; deleting it sends the unlockDelete Azure requires first, as our Recovery Services proxy does). Owned by ASO's `ResourceGroup` and `BackupVault`; generated | ours; ASO's `dataprotection` group has the backup vault, backup instances and policies (2026-11-24); `TestLiveDataProtectionResourceGuard` pending |
| `batch.azure.hfl.dev/v20250601` `BatchAccountsApplication`, `BatchAccountsPool` | Batch: an account's applications (the package entries pools install) and pools (VM size, image and node agent, fixed or automatic scaling, subnet, application packages by object or ARM ID, start task, user accounts and mount credentials from Secrets, VM extensions with protected settings from a Secret). Owned by ASO's `BatchAccount`; generated | ours; ASO's `batch` group has the account only (2026-11-24); `TestLiveBatchPool` pending |
| `logic.azure.hfl.dev/v20190501` `Workflow`, `IntegrationAccount`, `IntegrationAccountsAssembly`, `IntegrationAccountsBatchConfiguration`, `IntegrationAccountsSchema`, `IntegrationAccountsMap`, `IntegrationAccountsPartner`, `IntegrationAccountsAgreement`, `IntegrationAccountsCertificate`, `IntegrationAccountsSession` | Logic Apps: Consumption workflows (the definition, parameters of any JSON, access control, the integration account by object or ARM ID) and integration accounts with their B2B artifacts: XML schemas, maps, partners, AS2, X12 and EDIFACT agreements (their header passwords from Secrets), certificates (a Key Vault key by reference), batch configurations, sessions and assemblies. In a resource group, the children owned by our `IntegrationAccount`; generated | ours; ASO has no `logic` group (2026-11-24); `TestLiveLogicWorkflow` pending |
| `devices.azure.hfl.dev/v20230630` `IotHubsCertificate`, `IotHubsPrivateEndpointConnection`; `devices.azure.hfl.dev/v20261101` `ProvisioningService`, `ProvisioningServicesCertificate`, `ProvisioningServicesPrivateEndpointConnection` | IoT: an IoT hub's CA certificates and the approval of its private endpoint connections; the Device Provisioning Service (allocation policy, linked IoT hubs with their connection strings from Secrets, shared access policies whose keys Azure makes, IP filters) with its certificates and connections. Owned by ASO's `IotHub`, a resource group and our `ProvisioningService`; generated | ours; ASO's `devices` group has the IoT hub only (2026-11-24); `TestLiveProvisioningService` pending |
| `notificationhubs.azure.hfl.dev/v20230901` `NamespacesPrivateEndpointConnection` | Notification Hubs: approving or rejecting the connection a private endpoint made to a namespace. Owned by ASO's `Namespace`; generated | ours; ASO's `notificationhubs` group has the namespace, hubs and rules (2026-11-24); not live (a Standard namespace bills about $200 a month) |
| `datafactory.azure.hfl.dev/v20180601` `FactoriesManagedVirtualNetwork`, `FactoriesManagedVirtualNetworksManagedPrivateEndpoint`, `FactoriesCredential`, `FactoriesGlobalParameter`, `FactoriesPrivateEndpointConnection`, `FactoriesTrigger`, `FactoriesDataflow`, `FactoriesIntegrationRuntime`, `FactoriesAdfcdc`; linked services, one kind per type: `FactoriesLinkedServiceAzureBlobStorage`, `FactoriesLinkedServiceAzureBlobFS` (ADLS Gen2), `FactoriesLinkedServiceAzureSqlDatabase`, `FactoriesLinkedServiceAzureKeyVault`, `FactoriesLinkedServiceAzureSqlDW` (Synapse dedicated pool), `FactoriesLinkedServiceAzureSynapseArtifacts`, `FactoriesLinkedServiceCosmosDb`, `FactoriesLinkedServiceRestService`, `FactoriesLinkedServiceHttpServer`, `FactoriesLinkedServiceAzureDatabricks`, `FactoriesLinkedServiceAzureFileStorage`, `FactoriesLinkedServiceAzureTableStorage`, `FactoriesLinkedServiceAzureMySql`, `FactoriesLinkedServiceAzurePostgreSql`, `FactoriesLinkedServiceAzureSqlMI`, `FactoriesLinkedServiceSqlServer`, `FactoriesLinkedServiceSnowflakeV2`, `FactoriesLinkedServiceAmazonS3`, `FactoriesLinkedServiceGoogleCloudStorage`, `FactoriesLinkedServiceSftp`, `FactoriesLinkedServiceFileServer`, `FactoriesLinkedServiceSalesforceV2`, `FactoriesLinkedServiceOffice365`, `FactoriesLinkedServiceOdbc`, `FactoriesLinkedServiceAzureFunction`, `FactoriesLinkedServiceAzureBatch`, `FactoriesLinkedServiceAzureMLService`, `FactoriesLinkedServiceMySql`, `FactoriesLinkedServicePostgreSqlV2`, `FactoriesLinkedServiceAzureDataExplorer`, `FactoriesLinkedServiceAzureSearch`; datasets, one kind per type: `FactoriesDatasetDelimitedText`, `FactoriesDatasetParquet`, `FactoriesDatasetJson`, `FactoriesDatasetAvro`, `FactoriesDatasetOrc`, `FactoriesDatasetBinary`, `FactoriesDatasetExcel`, `FactoriesDatasetXml`, `FactoriesDatasetAzureSqlTable`, `FactoriesDatasetAzureSqlDWTable`, `FactoriesDatasetCosmosDbSqlApiCollection`, `FactoriesDatasetRestResource`, `FactoriesDatasetHttpFile`, `FactoriesDatasetAzureDatabricksDeltaLakeDataset`, `FactoriesDatasetAzureTable`, `FactoriesDatasetAzureMySqlTable`, `FactoriesDatasetAzurePostgreSqlTable`, `FactoriesDatasetAzureSqlMITable`, `FactoriesDatasetSqlServerTable`, `FactoriesDatasetSnowflakeV2Table`, `FactoriesDatasetSalesforceV2Object`, `FactoriesDatasetOffice365Table`, `FactoriesDatasetOdbcTable`, `FactoriesDatasetMySqlTable`, `FactoriesDatasetPostgreSqlV2Table`, `FactoriesDatasetAzureDataExplorerTable`, `FactoriesDatasetAzureSearchIndex`; `FactoriesPipeline` | Data Factory: a factory's managed virtual network (no DELETE in Azure: detach it) and its managed private endpoints, credentials (a user-assigned identity or a service principal), global parameters of any JSON, the approval of private endpoint connections; triggers (made stopped: starting one is a POST no kind makes), data flows, integration runtimes (managed or self-hosted; SSIS secure strings from Secrets) and change data capture. Owned by ASO's `Factory`; generated. Linked services and datasets are one kind per type (`docs/plan.md` section 2, "One kind per member of a union"): `properties.type` names the type, and every secret (a connection string, key, password or token) is a `SecretBase`, a `SecureString` whose value comes from a Secret or a Key Vault linked service's secret, never in the status. A pipeline is one kind whose activities are a named list of the commonest 25 types (a copy's sources and sinks the stores above), nested activities of a ForEach, If, Switch or Until free-form JSON (`docs/plan.md` §8 Q18, f89). A file in S3, Cloud Storage, SFTP, a file share or Azure Files is a file format dataset with that location. Not here yet: the other linked service, dataset and activity types (the V1 Snowflake and Salesforce connectors and Machine Learning Studio (classic) on purpose) | ours; ASO's `datafactory` group has the factory only (2026-11-28); `TestLiveDataFactoryChildren` pending |
| `synapse.azure.hfl.dev/v20210601` `WorkspacesSqlPool` (+ 11 pool children), `WorkspacesFirewallRule`, `WorkspacesAdministrator`, `WorkspacesSqlAdministrator`, `WorkspacesAzureADOnlyAuthentication`, `WorkspacesKey`, `WorkspacesEncryptionProtector`, `WorkspacesPrivateEndpointConnection`, `WorkspacesManagedIdentitySqlControlSetting`, `WorkspacesDedicatedSQLMinimalTlsSetting`, `WorkspacesAuditingSetting`, `WorkspacesExtendedAuditingSetting`, `WorkspacesSecurityAlertPolicy`, `WorkspacesVulnerabilityAssessment`, `WorkspacesIntegrationRuntime`, `PrivateLinkHub` | Synapse: a workspace's IP firewall rules, Entra admins and Entra-only authentication, customer-managed keys and the encryption protector, private endpoint connections, SQL settings (managed identity control, minimal TLS, auditing, extended auditing, security alerts, vulnerability assessment; storage keys from Secrets) and integration runtimes (managed, or self-hosted and linked; their secure strings from Secrets), and private link hubs in a resource group; dedicated SQL pools (`WorkspacesSqlPool`) and their geo-backup policy, maintenance window, transparent data encryption, auditing, extended auditing, security alert policy, vulnerability assessment, data masking policy and rules, workload groups and classifiers (`WorkspacesSqlPools...`). Owned by ASO's `Workspace`; generated. The workspace's and pool's settings have no DELETE in Azure: deleting the object leaves them. Not here: a pool's sensitivity labels and assessment baselines |
| `machinelearningservices.azure.hfl.dev/v20260901` `WorkspacesCode`, `WorkspacesComponent`, `WorkspacesData`, `WorkspacesEnvironment`, `WorkspacesModel` and their `...Version` kinds, the same five `Registries...` pairs, `WorkspacesDatastore`, `WorkspacesOutboundRule`, `WorkspacesPrivateEndpointConnection`, `WorkspacesOnlineEndpoint`, `WorkspacesBatchEndpoint` (+ deployments), `WorkspacesServerlessEndpoint`, `WorkspacesCapabilityHost`, `WorkspacesFeatureset`, `WorkspacesFeaturestoreEntity` (+ versions), `WorkspacesJob`, `WorkspacesSchedule` | Machine Learning: a workspace's and a registry's asset containers and versions (versions are immutable but for description, tags and stage), a workspace's datastores (Blob, Files, Data Lake, OneLake; account keys, SAS tokens, client secrets and certificates from Secrets, kept out of the status), managed network outbound rules and the approval of private endpoint connections; online, batch and serverless endpoints (keys from Secrets) and their deployments, capability hosts, feature sets and feature store entities and their versions; jobs (AutoML, command, pipeline, Spark, sweep: a job runs when made, and only its tags, name, description and archive flag change after) and schedules (cron or recurrence; creating a job, invoking a batch endpoint or running a monitor; the schedule's CRD has no descriptions, to fit a client-side apply). Owned by ASO's `Workspace` and `Registry`; generated |
| `monitor.azure.hfl.dev/v20260401` `PipelineGroup` | the Azure Monitor pipeline at the edge: on an Azure Arc-enabled cluster's custom location, syslog and OTLP receivers, batch and transformation processors, and exporters to a data collection rule, joined into pipelines. Owned by ASO's `ResourceGroup`; generated | ours; ASO's `monitor` group exports only the Azure Monitor workspace (2026-11-23); not live-tested (needs an Arc cluster) |
| `compute.azure.hfl.dev/v20260401` `VirtualMachinesDiagnosticRunCommand` | a virtual machine's diagnostic run commands: a script, script URI, command ID or gallery script version (by reference) run for diagnostics, the run-as password from a Secret. Owned by ASO's `VirtualMachine`; generated | ours; ASO exports no run command (2026-11-23); live part of `TestLiveVirtualMachineRunCommand` pending |
| `web.azure.hfl.dev/v20260715` `StaticSite`, `StaticSitesCustomDomain`, `StaticSitesLinkedBackend`, `StaticSitesUserProvidedFunctionApp`, `StaticSitesDatabaseConnection`, `StaticSitesPrivateEndpointConnection`, `SitesDomainOwnershipIdentifier`, `SitesPrivateEndpointConnection`, `SitesPublicCertificate`, `SitesVirtualNetworkConnection`, `SitesHybridConnection` | Azure Static Web Apps (with their custom domains, linked backends, bring-your-own function apps, database connections and private endpoint connections; the repository token and connection strings from Secrets) and more children of ASO's `Site`: domain ownership identifiers, private endpoint connections, public certificates, virtual network connections and hybrid connections (Relay connection strings from Secrets). ASO has none | ours; none in a release, `main` or an open pull request (2026-11-23); not live-tested |
| `sql.azure.hfl.dev/v20250101` `ServersPrivateEndpointConnection`; `app.azure.hfl.dev/v20260701` `ContainerAppsPrivateEndpointConnection`; `compute.azure.hfl.dev/v20260302` `DiskAccessesPrivateEndpointConnection`; `cache.azure.hfl.dev/v20241101` `RedisPrivateEndpointConnection`, `v20250401` `RedisEnterprisePrivateEndpointConnection`; `appconfiguration.azure.hfl.dev/v20240601` `ConfigurationStoresPrivateEndpointConnection`; `dbforpostgresql.azure.hfl.dev/v20250801` `FlexibleServersPrivateEndpointConnection`; `documentdb.azure.hfl.dev/v20240701` `MongoClustersPrivateEndpointConnection` | approving or rejecting the private endpoint connections an Azure SQL server, a container app, a disk access, an Azure Cache for Redis cache or Redis Enterprise cluster, an App Configuration store, a PostgreSQL flexible server or a MongoDB vCore cluster is asked for (a private endpoint makes a connection; the kind sets its state and description). Owned by ASO's `Server`, `ContainerApp`, `DiskAccess`, `Redis`, `RedisEnterprise`, `ConfigurationStore`, `FlexibleServer` and `MongoCluster`; generated, each at its owner's API version where it has them | ours; none in a release, `main` or an open pull request (2026-11-23); not live-tested |
| `sql.azure.hfl.dev/v20250101` `ServersJobAgent`, `ServersJobAgentsCredential`, `ServersJobAgentsJob`, `ServersJobAgentsJobsStep`, `ServersJobAgentsTargetGroup`, `ServersJobAgentsPrivateEndpoint`, `ServersDnsAlias` | Azure SQL Elastic Jobs (a job agent on a server with its job database, ASO's `ServersDatabase` by object; credentials with the password from a Secret; jobs on a schedule and their T-SQL steps, which name a target group and credential by object; target groups of servers, pools or databases; private endpoints the agent reaches targets through) and a server's DNS alias. Owned by ASO's `Server` (agent, alias) and each other; generated | ours; ASO's `sql.yaml` has them commented out, on `main` and in every open pull request (2026-11-23); not live-tested |
| `sql.azure.hfl.dev/v20250101` `ManagedInstancesAdministrator`, `ManagedInstancesAzureADOnlyAuthentication`, `ManagedInstancesEncryptionProtector`, `ManagedInstancesKey`, `ManagedInstancesSecurityAlertPolicy`, `ManagedInstancesVulnerabilityAssessment`, `ManagedInstancesAdvancedThreatProtectionSetting`, `ManagedInstancesPrivateEndpointConnection`, `ManagedInstancesDnsAlias`, `ManagedInstancesServerTrustCertificate`, `ManagedInstancesStartStopSchedule`, `ManagedInstancesDtc`, `ManagedInstancesServerConfigurationOption`, `ManagedInstancesSqlAgent`, `ManagedInstancesDistributedAvailabilityGroup`, `ManagedInstancesDatabasesBackupShortTermRetentionPolicy`, `ManagedInstancesDatabasesBackupLongTermRetentionPolicy`, `ManagedInstancesDatabasesSecurityAlertPolicy`, `ManagedInstancesDatabasesVulnerabilityAssessment`, `ManagedInstancesDatabasesAdvancedThreatProtectionSetting`, `ManagedInstancesDatabasesLedgerDigestUpload`, `InstancePool` | what an Azure SQL Managed Instance and its databases need beyond ASO's `ManagedInstance`, `ManagedInstancesDatabase` and TDE: the Microsoft Entra administrator and Entra-only authentication, customer-managed TDE keys and the encryption protector, threat detection, vulnerability assessments (storage keys from Secrets), private endpoint connections, DNS aliases, trust certificates, stop and start schedules, DTC, SQL Agent, the link to SQL Server, backup retention and ledger digests; and instance pools. Generated; the singletons Azure cannot delete take `serviceoperator.azure.com/reconcile-policy: detach-on-delete` | ours; ASO exports none of these on `main` or in an open pull request (2026-11-23); not live-tested (an instance takes hours) |
| `sql.azure.hfl.dev/v20250101` `ServersDevOpsAuditingSetting`, `ServersDatabasesDataMaskingPolicy`, `ServersDatabasesMaintenanceWindow`, `ServersDatabasesLedgerDigestUpload`, `ServersDatabasesWorkloadGroup`, `ServersDatabasesWorkloadGroupsWorkloadClassifier`, `ServersSqlVulnerabilityAssessmentsBaseline`, `ServersSqlVulnerabilityAssessmentsBaselinesRule` | an Azure SQL server's Microsoft support operations auditing (the storage key from a Secret), a database's dynamic data masking, maintenance window and ledger digest uploads, workload groups and classifiers of a dedicated SQL pool, and the baselines of the express vulnerability assessment. Owned by ASO's `Server` and `ServersDatabase` or our assessment; generated; the singletons Azure cannot delete take `detach-on-delete` | ours; ASO's `sql.yaml` has most of them commented out, on `main` and in every open pull request (2026-11-23); `TestLiveSqlServerExtras` pending |
| `cognitiveservices.azure.hfl.dev/v20260901` `AccountsManagedNetwork`, `AccountsManagedNetworksOutboundRule`, `AccountsRaiTopic`, `AccountsRaiToolLabel`, `AccountsProjectsApplication`, `AccountsProjectsApplicationsAgentDeployment`, `RaiPolicy`, `RaiExternalSafetyProvider` | Microsoft Foundry's managed network for an account and its outbound rules (FQDN, private endpoint to a resource by object or ARM ID, service tag), custom RAI topics and tool labels, a project's agent applications and their hosted or managed deployments, and a subscription's RAI policies and external safety providers. Owned by ASO's `Account` and `Project`, each other, or a subscription; generated from the 2026-09-01 spec, the only one with them | ours; ASO's `cognitiveservices.yaml` exports the account, deployments and projects only, on `main` and in every open pull request (2026-11-23); not live-tested |
| `web.azure.hfl.dev/v20260715` `SitesSitecontainer`, `SitesFunction`, `SitesPremieraddon`, `SitesPrivateAccess`; on a slot `SitesSlotsSitecontainer`, `SitesSlotsFunction`, `SitesSlotsPremieraddon`, `SitesSlotsPrivateAccess`, `SitesSlotsConfigAuthSettingsV2`, `SitesSlotsConfigLogs`, `SitesSlotsBasicPublishingCredentialsPolicyFtp`, `SitesSlotsBasicPublishingCredentialsPolicyScm`, `SitesSlotsDomainOwnershipIdentifier`, `SitesSlotsPrivateEndpointConnection`, `SitesSlotsPublicCertificate`, `SitesSlotsVirtualNetworkConnection`, `SitesSlotsHybridConnection` | an App Service app's sidecar containers (the registry password from a Secret), functions, premier add-ons and private access, and the same on a deployment slot with the slot's own authentication and log settings, publishing policies, domain ownership identifiers, private endpoint connections, public certificates, network and hybrid connections. Owned by ASO's `Site` or our `SitesSlot`; generated. A fixed-name section (private access, a slot's settings and policies) stays with its app when its object is deleted | ours; none in a release, `main` or an open pull request (2026-11-23); `TestLiveSiteContainers` pending |
| `web.azure.hfl.dev/v20260715` `HostingEnvironment`, `HostingEnvironmentsConfigurationNetworking`, `HostingEnvironmentsConfigurationCustomDnsSuffix`, `HostingEnvironmentsPrivateEndpointConnection` | an App Service Environment v3 in a subnet (by object or ARM ID), its networking settings (FTP, remote debugging, private endpoints, inbound address), its custom DNS suffix with the Key Vault certificate for it, and approval of its private endpoint connections; a `Site` runs in it through ASO's `hostingEnvironmentProfile`. Owned by ASO's `ResourceGroup`; generated. The networking settings stay with the environment when their object is deleted | ours; none in a release, `main` or an open pull request (2026-11-23); not live-tested (an environment takes hours and bills while it exists) |
| `hardwaresecuritymodules.azure.hfl.dev/v20250331` `CloudHsmCluster`, `CloudHsmClustersPrivateEndpointConnection`, `DedicatedHsm`; `purview.azure.hfl.dev/v20211201` `Account`, `AccountsKafkaConfiguration`, `AccountsPrivateEndpointConnection`; `network.azure.hfl.dev/v20260301` `DdosCustomPolicy`, `SecurityPartnerProvider`; `cdn.azure.hfl.dev/v20261001` `CdnWebApplicationFirewallPolicy` | Azure Cloud HSM clusters with their private endpoint connections, Dedicated HSMs, Microsoft Purview accounts with their Kafka configurations and private endpoint connections, DDoS custom policies, security partner providers, and Azure CDN Web Application Firewall policies; ASO has none | ours; none in a release, `main` or an open pull request (2026-11-11, 2026-11-17) |
| `documentdb.azure.hfl.dev/v20240815` `DatabaseAccountsGremlinDatabase`, `DatabaseAccountsGremlinDatabasesGraph`, `DatabaseAccountsCassandraKeyspace`, `DatabaseAccountsCassandraKeyspacesTable`, `DatabaseAccountsTable`, their five `...ThroughputSetting` kinds, `DatabaseAccountsService`, `DatabaseAccountsSqlRoleDefinition`, `DatabaseAccountsPrivateEndpointConnection`, `DatabaseAccountsSqlDatabasesClientEncryptionKey` | the Cosmos DB APIs and pieces ASO's `DatabaseAccount` lacks: Gremlin databases and graphs, Cassandra keyspaces and tables, Table API tables and the throughput of each, dedicated gateways and other services (one of `sqlDedicatedGateway`, `dataTransfer`, `graphAPICompute`, `materializedViewsBuilder`), SQL role definitions (the name must be a GUID: give it as `azureName`), private endpoint connections and Always Encrypted client encryption keys (owned by ASO's `SqlDatabase`). Owned by ASO's `DatabaseAccount` or our parent kind; generated at 2024-08-15, the account's version | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-12) |
| `sql.azure.hfl.dev/v20250101` `ServersSqlVulnerabilityAssessment`, `ServersDatabasesGeoBackupPolicy` | an Azure SQL server's express vulnerability assessment (`sqlVulnerabilityAssessments/default`; ASO's `ServersVulnerabilityAssessment` is the classic, storage-backed one) and a database's geo-backup policy (`geoBackupPolicies/Default`, turned off for a DataWarehouse database; Azure cannot delete it: give it `serviceoperator.azure.com/reconcile-policy: detach-on-delete`). Owned by ASO's `Server` and `ServersDatabase`; generated at 2025-01-01, their version | ours; ASO leaves the geo-backup policy out of its `sql.yaml` and has no express assessment (2026-11-13) |
| `cognitiveservices.azure.hfl.dev/v20250601` `AccountsRaiPolicy`, `AccountsRaiBlocklist`, `AccountsRaiBlocklistsRaiBlocklistItem`, `AccountsEncryptionScope`, `AccountsCommitmentPlan`, `CommitmentPlan`, `CommitmentPlansAccountAssociation`, `AccountsPrivateEndpointConnection`, `AccountsDefenderForAISetting`, `AccountsConnection`, `AccountsProjectsConnection`, `AccountsCapabilityHost`, `AccountsProjectsCapabilityHost` | what an Azure AI services (Cognitive Services, Azure OpenAI, AI Foundry) account needs beside ASO's `Account`, `Deployment` and `Project`: content filters (RAI policies) and blocklists with their items, encryption scopes, commitment plans (an account's, or a shared one in a resource group with its account associations), private endpoint connections, Defender for AI, connections of an account or a project (one of the credential types; keys, tokens and secrets from Secrets) and capability hosts. Owned by ASO's `Account` or `Project`, a resource group or our parent kind; generated at 2025-06-01, the account's version | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-12) |
| `automation.azure.hfl.dev/v20241023` `AutomationAccount` and its `AutomationAccountsCertificate`, `...Configuration`, `...Connection`, `...ConnectionType`, `...Credential`, `...HybridRunbookWorkerGroup`, `AutomationAccountsHybridRunbookWorker`, `...JobSchedule`, `...Module`, `...PrivateEndpointConnection`, `...Runbook`, `...RuntimeEnvironment`, `...RuntimeEnvironmentsPackage`, `...Schedule`, `...SoftwareUpdateConfiguration`, `...SourceControl`, `...Variable`, `...Watcher`, `...Webhook` | Azure Automation: an account (what a Log Analytics workspace links to) and its runbooks, schedules and job schedules, modules, runtime environments and their packages, variables, certificates, credentials and connections (the PFX, password, field values, source control tokens and a webhook's URI from Secrets), hybrid worker groups and workers, DSC configurations, update management schedules, source control, watchers and webhooks; ASO has no Automation group. An account writes its DSC server endpoint, which Azure does not return with the account, to the ConfigMap `operatorSpec.configMaps.dscServerEndpoint` names. Owned by a resource group, then by our account; generated | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-12) |
| `app.azure.hfl.dev/v20260101` `ConnectedEnvironment`, `ConnectedEnvironmentsCertificate`, `ConnectedEnvironmentsDaprComponent`, `ConnectedEnvironmentsStorage`, `ContainerAppsSourceControl`, `ManagedEnvironmentsHttpRouteConfig`, `ManagedEnvironmentsMaintenanceConfiguration`, `ManagedEnvironmentsPrivateEndpointConnection`, `SessionPool` | the rest of Container Apps that ASO's 2025-01-01 kinds lack: Arc-connected environments and their certificates, Dapr components and storages, a container app's source control (GitHub Actions), an environment's HTTP route configs (path-based routing to apps), planned maintenance windows and private endpoint connections, and dynamic session pools. Owned by a resource group, ASO's `ManagedEnvironment` or `ContainerApp`, or our parent kind; generated at 2026-01-01, the newest stable | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-12) |
| `app.azure.hfl.dev/v20260101` `ManagedEnvironmentsStorage`; `v20260302preview` `ManagedEnvironmentsJavaComponent`, `ManagedEnvironmentsDaprSubscription`; `v20260701` `ManagedEnvironmentsDotNetComponent` | more children of a Container Apps environment: an Azure Files or NFS storage (its account key from a Secret or from Key Vault, `accountKeyVaultProperties`; moved from 2025-01-01 on 2026-11-13), a Java component of any type (Spring Boot Admin, Spring Cloud Config, Eureka, Gateway with its routes, Nacos; moved from 2025-01-01, whose types stop at three; an ingress FQDN in the status), a Dapr pub/sub subscription (preview only) and a .NET component (the Aspire dashboard). Owned by ASO's `ManagedEnvironment`; generated | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-13) |
| `app.azure.hfl.dev/v20251002preview` `ManagedEnvironment`; `v20260701` `ContainerApp` | a Container Apps environment and a container app beside ASO's (2025-01-01), for the fields ASO's version lacks: the environment's Application Insights and OpenTelemetry settings (the connection string and a Datadog key from Secrets), ingress settings, public network access, availability zones and disk encryption with a Key Vault key (2025-10-02-preview is the one version with all of them); the app's `kind` (`functionapp`, `workflowapp`). Owned by ASO's `ResourceGroup`; our environment's children, whose owner kind is ASO's environment, name ours by `owner.armId`. Generated | ours beside ASO's; ASO's pin, `main`, its release and its open pull requests stop at 2025-01-01 (2026-11-13) |
| `storage.azure.hfl.dev/v20260601` `StorageAccountsLocalUser`, `StorageAccountsEncryptionScope`, `StorageAccountsInventoryPolicy`, `StorageAccountsObjectReplicationPolicy`, `StorageAccountsPrivateEndpointConnection`, `StorageAccountsStorageTaskAssignment` | what a storage account needs beside ASO's `StorageAccount` and its services: SFTP and NFSv3 local users (their password is Azure's, made by an action: not a field), encryption scopes, blob inventory and object replication policies, private endpoint connections and storage task assignments. Owned by ASO's `StorageAccount`; generated at 2026-06-01, the account's version | ours; none at ASO's pin, in a release, in `main` or in an open pull request (2026-11-12) |
| `authorization.azure.hfl.dev/v20200501` `ManagementLock` | a management lock (`Microsoft.Authorization/locks`, `CanNotDelete` or `ReadOnly`, with notes and its owners' application IDs) on a subscription, resource group or resource, owned by an ASO resource the manager reads (`controllers.OwnerTypes()`), one of ours, or an ARM ID; generated since 2026-11-15 (it was the hand-written `v1`, the first plain ARM kind here; `docs/plan.md`, section 2, "ManagementLock") | ours; ASO issue [#3756](https://github.com/Azure/azure-service-operator/issues/3756), open, needs a design for the lock's four scopes |
| `databricks.azure.hfl.dev/v20260101` `AccessConnector`, `Workspace`, `WorkspacesVirtualNetworkPeering`, `WorkspacesPrivateEndpointConnection` | Azure Databricks: workspaces, the access connectors their Unity Catalog storage is reached with, VNet peerings and the approval of private endpoint connections. Owned by ASO's `ResourceGroup` or our `Workspace`; generated, with upstream pull request #5028's configuration and kind names at the newest stable API version | ASO's open draft pull request #5028 (v20240501); not released (2026-12-22); not live-tested |
| `relay.azure.hfl.dev/v20260101` `Namespace`, `NamespacesHybridConnection`, `NamespacesWcfRelay`, `NamespacesAuthorizationRule`, `NamespacesHybridConnectionsAuthorizationRule`, `NamespacesWcfRelaysAuthorizationRule`, `NamespacesNetworkRuleSet`, `NamespacesPrivateEndpointConnection` | Azure Relay. Owned by ASO's `ResourceGroup` or our `Namespace`; generated. A rule's keys and connection strings are not written to a Secret | ASO has none; not released, on `main` or in an open pull request (2026-12-22); not live-tested |
| `dashboard.azure.hfl.dev/v20250801` `Grafana`, `GrafanaIntegrationFabric`, `GrafanaManagedPrivateEndpoint`, `GrafanaPrivateEndpointConnection`, `Dashboard` | Azure Managed Grafana and Azure Monitor dashboards with Grafana. Owned by ASO's `ResourceGroup` or our `Grafana`; generated. The SMTP password comes from a Secret | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `desktopvirtualization.azure.hfl.dev/v20251010` `HostPool`, `HostPoolsMsixPackage`, `HostPoolsPrivateEndpointConnection`, `ApplicationGroup`, `ApplicationGroupsApplication`, `Workspace`, `WorkspacesPrivateEndpointConnection`, `ScalingPlan`, `ScalingPlansPooledSchedule`, `ScalingPlansPersonalSchedule`, `AppAttachPackage` | Azure Virtual Desktop. Owned by ASO's `ResourceGroup` or our `HostPool`, `ApplicationGroup`, `Workspace` or `ScalingPlan`; generated. A scaling plan's schedules are objects of their own, not a list in its spec. A host pool's registration token is not shown | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `devcenter.azure.hfl.dev/v20250201` `DevCenter`, `DevCentersAttachedNetwork`, `DevCentersCatalog`, `DevCentersDevBoxDefinition`, `DevCentersGallery`, `DevCentersProjectPolicy`, `NetworkConnection`, `Project`, `ProjectsCatalog`, `ProjectsPool`, `ProjectsPoolsSchedule` | Microsoft Dev Box, which Microsoft retires on 2028-09-18. Owned by ASO's `ResourceGroup` or our `DevCenter`, `Project` or `ProjectsPool`; generated. A network connection's domain password comes from a Secret | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `loadtestservice.azure.hfl.dev` `LoadTest` (`v20221201`), `PlaywrightWorkspace` (`v20250901`) | Azure Load Testing and Playwright Workspaces. Owned by ASO's `ResourceGroup`; generated. The tests themselves are the service's data plane | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `sqlvirtualmachine.azure.hfl.dev/v20231001` `SqlVirtualMachine`, `SqlVirtualMachineGroup`, `SqlVirtualMachineGroupsAvailabilityGroupListener` | SQL Server on Azure VMs. Owned by ASO's `ResourceGroup` or our `SqlVirtualMachineGroup`; generated. Passwords and keys come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `chaos.azure.hfl.dev/v20250101` `Experiment`, `Target`, `TargetsCapability` | Azure Chaos Studio. An `Experiment` is owned by ASO's `ResourceGroup`; a `Target` is an extension resource of the resource it is for; a capability is owned by our `Target`; generated. Making an experiment does not run it | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `healthcareapis.azure.hfl.dev/v20240331` `Workspace`, `WorkspacesDicomservice`, `WorkspacesFhirservice`, `WorkspacesIotconnector`, `WorkspacesIotconnectorsFhirdestination`, `WorkspacesPrivateEndpointConnection` | Azure Health Data Services. Owned by ASO's `ResourceGroup`, our `Workspace` or our `WorkspacesIotconnector`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `elasticsan.azure.hfl.dev/v20250901` `ElasticSan`, `ElasticSansVolumegroup`, `ElasticSansVolumegroupsVolume`, `ElasticSansVolumegroupsSnapshot`, `ElasticSansPrivateEndpointConnection` | Azure Elastic SAN. Owned by ASO's `ResourceGroup`, our `ElasticSan` or our `ElasticSansVolumegroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `digitaltwins.azure.hfl.dev/v20230131` `DigitalTwinsInstance`, `DigitalTwinsInstancesEndpoint`, `DigitalTwinsInstancesTimeSeriesDatabaseConnection`, `DigitalTwinsInstancesPrivateEndpointConnection` | Azure Digital Twins. Owned by ASO's `ResourceGroup` or our `DigitalTwinsInstance`; generated. An endpoint's connection strings and keys come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `attestation.azure.hfl.dev/v20210601` `AttestationProvider`, `AttestationProvidersPrivateEndpointConnection` | Azure Attestation. Owned by ASO's `ResourceGroup` or our `AttestationProvider`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `codesigning.azure.hfl.dev/v20251013` `CodeSigningAccount`, `CodeSigningAccountsCertificateProfile` | Trusted Signing. Owned by ASO's `ResourceGroup` or our `CodeSigningAccount`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `confidentialledger.azure.hfl.dev/v20260223` `Ledger` | Azure Confidential Ledger. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `analysisservices.azure.hfl.dev/v20170801` `Server` | Azure Analysis Services. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `fabric.azure.hfl.dev/v20231101` `Capacity` | Microsoft Fabric capacities. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `graphservices.azure.hfl.dev/v20230413` `Account` | Microsoft Graph metered API billing accounts. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `maps.azure.hfl.dev/v20230601` `Account` | Azure Maps. Owned by ASO's `ResourceGroup`; generated. An account's keys are not shown | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `networkfunction.azure.hfl.dev/v20221101` `AzureTrafficCollector`, `AzureTrafficCollectorsCollectorPolicy` | Azure Traffic Collector (ExpressRoute flow logs). Owned by ASO's `ResourceGroup` or our `AzureTrafficCollector`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `powerbidedicated.azure.hfl.dev/v20210101` `Capacity`, `AutoScaleVCore` | Power BI Embedded. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `standbypool.azure.hfl.dev/v20260401` `StandbyVirtualMachinePool`, `StandbyContainerGroupPool` | Standby Pools. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `storagediscovery.azure.hfl.dev/v20250901` `StorageDiscoveryWorkspace` | Azure Storage Discovery. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `videoindexer.azure.hfl.dev/v20250401` `Account`, `AccountsPrivateEndpointConnection` | Azure AI Video Indexer. Owned by ASO's `ResourceGroup` or our `Account`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `storagemover.azure.hfl.dev/v20260501` `StorageMover`, `StorageMoversAgent`, `StorageMoversConnection`, `StorageMoversEndpoint`, `StorageMoversProject`, `StorageMoversProjectsJobDefinition` | Azure Storage Mover. Owned by ASO's `ResourceGroup`, our `StorageMover` or our `StorageMoversProject`; generated. An endpoint names its credentials by Key Vault secret URI; making a job definition runs nothing unless it has an active `schedule` | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `fileshares.azure.hfl.dev/v20260601` `FileShare`, `FileSharesFileShareSnapshot`, `FileSharesPrivateEndpointConnection` | Azure file shares without a storage account. Owned by ASO's `ResourceGroup` or our `FileShare`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `storagecache.azure.hfl.dev/v20260801` `AmlFilesystem`, `AmlFilesystemsImportJob`, `AmlFilesystemsAutoImportJob`, `AmlFilesystemsAutoExportJob`, `AmlFilesystemsExpansionJob` | Azure Managed Lustre. Owned by ASO's `ResourceGroup` or our `AmlFilesystem`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `datashare.azure.hfl.dev/v20210801` `Account`, `AccountsShare`, `AccountsSharesDataSet`, `AccountsSharesInvitation`, `AccountsSharesSynchronizationSetting`, `AccountsShareSubscription`, `AccountsShareSubscriptionsDataSetMapping`, `AccountsShareSubscriptionsTrigger` | Azure Data Share. Owned by ASO's `ResourceGroup`, our `Account`, `AccountsShare` or `AccountsShareSubscription`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `deviceupdate.azure.hfl.dev/v20230701` `Account`, `AccountsInstance`, `AccountsPrivateEndpointConnection` | Device Update for IoT Hub. Owned by ASO's `ResourceGroup` or our `Account`; generated. A diagnostic storage connection string comes from a Secret and is in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `solutions.azure.hfl.dev/v20210701` `Application`, `ApplicationDefinition`, `JitRequest` | Azure Managed Applications. Owned by ASO's `ResourceGroup`; generated. An application's parameters and outputs are not in its status: either may hold a secure value. A definition's package, artifact and notification URLs may each be given as text or, when the URL carries a token, from a Secret; the status shows none of them | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `servicefabricmanagedclusters.azure.hfl.dev/v20260201` `ManagedCluster`, `ManagedClustersNodeType`, `ManagedClustersApplicationType`, `ManagedClustersApplicationTypesVersion`, `ManagedClustersApplication`, `ManagedClustersApplicationsService` | Service Fabric managed clusters. Owned by ASO's `ResourceGroup` or our `ManagedCluster`, `ManagedClustersApplicationType` or `ManagedClustersApplication`; generated. The administrator password and extension credentials come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `servicefabric.azure.hfl.dev/v20210601` `Cluster`, `ClustersApplicationType`, `ClustersApplicationTypesVersion`, `ClustersApplication`, `ClustersApplicationsService` | Service Fabric classic clusters. Owned by ASO's `ResourceGroup` or our `Cluster`, `ClustersApplicationType` or `ClustersApplication`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `devopsinfrastructure.azure.hfl.dev/v20260602` `Pool` | Managed DevOps Pools. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `streamanalytics.azure.hfl.dev/v20200301` `StreamingJob`, `Cluster`, `ClustersPrivateEndpoint` | Azure Stream Analytics. Owned by ASO's `ResourceGroup` or our `Cluster`; generated. A job's inputs, outputs, functions and query are in its spec. Their keys and passwords come from Secrets and are in no status. Making a job does not start it | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `avs.azure.hfl.dev/v20260301` `PrivateCloud`, `PrivateCloudsAddon`, `PrivateCloudsAuthorization`, `PrivateCloudsCloudLink`, `PrivateCloudsCluster`, `PrivateCloudsClustersDatastore`, `PrivateCloudsClustersPlacementPolicy`, `PrivateCloudsGlobalReachConnection`, `PrivateCloudsHcxEnterpriseSite`, `PrivateCloudsIscsiPath`, `PrivateCloudsLicense`, `PrivateCloudsPureStoragePolicy`, `PrivateCloudsWorkloadNetworksDhcpConfiguration`, `PrivateCloudsWorkloadNetworksDnsService`, `PrivateCloudsWorkloadNetworksDnsZone`, `PrivateCloudsWorkloadNetworksPortMirroringProfile`, `PrivateCloudsWorkloadNetworksPublicIP`, `PrivateCloudsWorkloadNetworksSegment`, `PrivateCloudsWorkloadNetworksVmGroup` | Azure VMware Solution. Owned by ASO's `ResourceGroup`, our `PrivateCloud` (what is in its workload network too) or our `PrivateCloudsCluster`; generated. Passwords and license keys come from Secrets and are in no status; an ExpressRoute authorization's key and an HCX site's activation key, which Azure makes, go to a Secret `operatorSpec.secrets` names | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `nginx.azure.hfl.dev/v20251101` `NginxDeployment`, `NginxDeploymentsApiKey`, `NginxDeploymentsCertificate`, `NginxDeploymentsConfiguration`, `NginxDeploymentsWafPolicy` | NGINXaaS for Azure (a marketplace purchase from F5). Owned by ASO's `ResourceGroup` or our `NginxDeployment`; generated. An API key and a configuration's protected files come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `dynatrace.azure.hfl.dev/v20240424` `Monitor`, `MonitorsMonitoredSubscription`, `MonitorsSingleSignOnConfiguration`, `MonitorsTagRule` | Azure Native Dynatrace Service (a marketplace purchase). Owned by ASO's `ResourceGroup` or our `Monitor`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `datadog.azure.hfl.dev/v20250611` `Monitor`, `MonitorsMonitoredSubscription`, `MonitorsSingleSignOnConfiguration`, `MonitorsTagRule` | Azure Native Datadog Service (a marketplace purchase). Owned by ASO's `ResourceGroup` or our `Monitor`; generated. The keys that link a Datadog organization come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `qumulo.azure.hfl.dev/v20260416` `FileSystem` | Azure Native Qumulo (a marketplace purchase). Owned by ASO's `ResourceGroup`; generated. The administrator password and the owner's email address come from Secrets | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `servicenetworking.azure.hfl.dev/v20260301` `TrafficController`, `TrafficControllersAssociation`, `TrafficControllersFrontend`, `TrafficControllersSecurityPolicy`, `TrafficControllersPrivateEndpointConnection` | Application Gateway for Containers. Owned by ASO's `ResourceGroup` or our `TrafficController`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `aad.azure.hfl.dev/v20221201` `DomainService`, `DomainServicesOuContainer` | Microsoft Entra Domain Services. Owned by ASO's `ResourceGroup` or our `DomainService`; generated. The LDAPS certificate, its password, trust passwords and a container account's password come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `kubernetes.azure.hfl.dev/v20260501` `ConnectedCluster` | Azure Arc-enabled Kubernetes. Owned by ASO's `ResourceGroup`; generated. The agent in the cluster connects it: this object installs no agent | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `apicenter.azure.hfl.dev/v20240301` `Service`, `ServicesMetadataSchema`, `ServicesWorkspace`, `ServicesWorkspacesEnvironment`, `ServicesWorkspacesApi`, `ServicesWorkspacesApisVersion`, `ServicesWorkspacesApisVersionsDefinition`, `ServicesWorkspacesApisDeployment` | Azure API Center. Owned by ASO's `ResourceGroup`, our `Service`, `ServicesWorkspace` or what is under it; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `virtualmachineimages.azure.hfl.dev/v20251001` `ImageTemplate`, `ImageTemplatesTrigger` | Azure VM Image Builder. Owned by ASO's `ResourceGroup` or our `ImageTemplate`; generated. A template builds no image by itself: its `autoRun`, a trigger or Azure's run action does | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `azurefleet.azure.hfl.dev/v20260801` `Fleet` | Azure Compute Fleet. Owned by ASO's `ResourceGroup`; generated. The machines' password, custom data and extension credentials come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `managedservices.azure.hfl.dev/v20221001` `RegistrationDefinition`, `RegistrationAssignment` | Azure Lighthouse. Extension resources, on a subscription or a resource group; generated. `azureName` is a GUID | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `guestconfiguration.azure.hfl.dev/v20240405` `GuestConfigurationAssignment` | Azure Machine Configuration. An extension resource of a virtual machine, a scale set or an Azure Arc machine; generated. Parameter values and a package URL with a token come from Secrets | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `extendedlocation.azure.hfl.dev/v20210815` `CustomLocation` | Azure Arc custom locations. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `resourceconnector.azure.hfl.dev/v20221027` `Appliance` | Azure Arc resource bridges. Owned by ASO's `ResourceGroup`; generated. This object installs no appliance | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `healthbot.azure.hfl.dev/v20251101` `HealthBot` | Azure AI Health Bot. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `iotcentral.azure.hfl.dev/v20210601` `IotApp` | Azure IoT Central applications. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `durabletask.azure.hfl.dev/v20260201` `Scheduler`, `SchedulersTaskHub`, `SchedulersRetentionPolicy`, `SchedulersPrivateEndpointConnection` | Durable Task Scheduler. Owned by ASO's `ResourceGroup` or our `Scheduler`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `storageactions.azure.hfl.dev/v20260301` `StorageTask` | Azure Storage Actions. Owned by ASO's `ResourceGroup`; generated. A task runs only where a storage account has an assignment of it | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `healthdataaiservices.azure.hfl.dev/v20240920` `DeidService`, `DeidServicesPrivateEndpointConnection` | Azure Health Data Services de-identification. Owned by ASO's `ResourceGroup` or our `DeidService`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `aadiam.azure.hfl.dev` `DiagnosticSetting` (`v20170401`), `PrivateLinkForAzureAd`, `PrivateLinkForAzureAdPrivateEndpointConnection` (`v20200301`) | Microsoft Entra's sign-in and audit log export, and private links to Microsoft Entra. A diagnostic setting is on the tenant and has no owner; the rest are owned by ASO's `ResourceGroup` or our `PrivateLinkForAzureAd`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `cloudngfw.azure.hfl.dev/v20260601` `Firewall`, `FirewallsMetric`, `FirewallsCustomCaptureConfiguration`, `LocalRulestack`, `LocalRulestacksLocalRule`, `LocalRulestacksCertificate`, `LocalRulestacksFqdnlist`, `LocalRulestacksPrefixlist`, `GlobalRulestack`, `GlobalRulestacksPreRule`, `GlobalRulestacksPostRule`, `GlobalRulestacksCertificate`, `GlobalRulestacksFqdnlist`, `GlobalRulestacksPrefixlist` | Cloud NGFW by Palo Alto Networks (a marketplace purchase). Owned by ASO's `ResourceGroup`, our `Firewall` or our `LocalRulestack`; a `GlobalRulestack` is on the tenant and has no owner; generated. A rule's `azureName` is its priority | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `newrelic.azure.hfl.dev/v20260601` `Monitor`, `MonitorsMonitoredSubscription`, `MonitorsTagRule` | Azure Native New Relic Service (a marketplace purchase). Owned by ASO's `ResourceGroup` or our `Monitor`; generated. The ingestion key comes from a Secret and is in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `elastic.azure.hfl.dev/v20250601` `Monitor`, `MonitorsMonitoredSubscription`, `MonitorsOpenAIIntegration`, `MonitorsTagRule` | Azure Native Elastic Service (a marketplace purchase). Owned by ASO's `ResourceGroup` or our `Monitor`; generated. The Azure OpenAI key comes from a Secret and is in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `oracle.azure.hfl.dev/v20260601` `OracleSubscription`, `ResourceAnchor`, `NetworkAnchor`, `AutonomousDatabase`, `AutonomousDatabasesAutonomousDatabaseBackup`, `CloudExadataInfrastructure`, `CloudVmCluster`, `CloudVmClustersVirtualNetworkAddress`, `DbSystem`, `ExadbVmCluster`, `ExascaleDbStorageVault`, `GoldenGateDeployment`, `GoldenGateConnection` | Oracle Database@Azure (a marketplace purchase). Owned by ASO's `ResourceGroup`, our `AutonomousDatabase` or our `CloudVmCluster`; the `OracleSubscription` is on the subscription; generated. Administrator passwords and GoldenGate credentials come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `hybridcompute.azure.hfl.dev/v20260901` `Machine`, `MachinesExtension`, `MachinesApplication`, `MachinesRunCommand`, `MachinesLicenseProfile`, `License`, `Gateway`, `PrivateLinkScope`, `PrivateLinkScopesPrivateEndpointConnection`, `Setting` | Azure Arc-enabled servers. Owned by ASO's `ResourceGroup`, our `Machine` or our `PrivateLinkScope`; a `Setting` is an extension resource; generated. The agent on a machine connects it: a `Machine` installs no agent. Extension credentials, run command passwords and URLs with a token come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `hybridconnectivity.azure.hfl.dev/v20270101` `Endpoint`, `EndpointsServiceConfiguration`, `PublicCloudConnector`, `SolutionConfiguration` | Azure Arc connectivity: endpoints to machines, and connectors to AWS and Google Cloud. Extension resources, but a `PublicCloudConnector` is owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `scvmm.azure.hfl.dev/v20250313` `VmmServer`, `Cloud`, `VirtualNetwork`, `VirtualMachineTemplate`, `AvailabilitySet`, `VirtualMachineInstance`, `VirtualMachineInstancesGuestAgent` | Azure Arc-enabled System Center Virtual Machine Manager. Owned by ASO's `ResourceGroup`; an instance is an extension resource of our `Machine`; generated. Passwords and product keys come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `azurestackhci.azure.hfl.dev/v20261001` `Cluster`, `ClustersDeploymentSetting`, `ClustersSecuritySetting`, `ClustersArcSetting`, `ClustersArcSettingsExtension`, `EdgeDevice`, `EdgeMachine`, `EdgeMachinesDeploymentSetting`, `EdgeMachinesSecuritySetting`, `EdgeMachinesDisk` | Azure Local clusters, edge devices and machines. Owned by ASO's `ResourceGroup`, our `Cluster`, `ClustersArcSetting` or `EdgeMachine`; an `EdgeDevice` is an extension resource of our `Machine`; generated. Extension credentials and an ownership voucher come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `azurestackhcivm.azure.hfl.dev/v20240101` `VirtualMachineInstance`, `VirtualMachineInstancesGuestAgent`, `GalleryImage`, `MarketplaceGalleryImage`, `LogicalNetwork`, `NetworkInterface`, `StorageContainer`, `VirtualHardDisk` | Azure Local virtual machines. Owned by ASO's `ResourceGroup`; an instance is an extension resource of our `Machine`; generated. Passwords, and URLs with a credential, come from Secrets and are in no status | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `hybridcontainerservice.azure.hfl.dev/v20240101` `ProvisionedClusterInstance`, `ProvisionedClusterInstancesAgentPool`, `ProvisionedClusterInstancesHybridIdentityMetadata`, `VirtualNetwork` | AKS on Azure Local. An instance is an extension resource of our `ConnectedCluster` and owns its agent pools; a `VirtualNetwork` is owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `network.azure.hfl.dev/v20260301` `CustomIpPrefix`, `DscpConfiguration`, `IpAllocation`, `VirtualNetworkAppliance`, `ServiceGateway`, `InterconnectGroup` | Ranges of your own public addresses, QoS markings, address allocations, virtual network appliances, service gateways and interconnect groups. Owned by ASO's `ResourceGroup`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `costmanagement.azure.hfl.dev/v20260601` `MarkupRule`, `CostAllocationRule` | Billing markup and cost allocation rules, owned by a billing profile or a billing account by ARM ID (`owner.armId`); generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `storagesync.azure.hfl.dev/v20251201` `StorageSyncService`, `StorageSyncServicesPrivateEndpointConnection`, `StorageSyncServicesSyncGroup`, `StorageSyncServicesSyncGroupsCloudEndpoint`, `StorageSyncServicesSyncGroupsServerEndpoint` | Azure File Sync. Owned by ASO's `ResourceGroup`, our `StorageSyncService` or our `StorageSyncServicesSyncGroup`; generated. A server registers itself through its agent | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `costmanagement.azure.hfl.dev/v20260601` `View` | Cost Management views, saved on any scope (an extension resource); generated. `and` and `or` of a filter are free-form JSON. Its latest eTag goes with each change | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |
| `network.azure.hfl.dev/v20260301` `NetworkWatchersConnectionAnalyzer` | Network Watcher connection analyzers. Owned by ASO's `NetworkWatcher`; generated | ASO has none: not released, on `main` or in an open pull request (2026-12-23); not live-tested |

## Coverage

<!-- coverage:start -->
![Azure coverage by attributes and by resources: official, ours beyond official, uncovered](docs/coverage/bars/_total.svg)

Of the 32,589 writable attributes of the 2,424 ARM resources in the Azure REST API specs, ASO v2 covers 16.6% and our kinds cover a further 30.8%; 52.7% are in neither. Blue is ASO, green is what only we cover, grey is what neither does. Each field counts once: a definition used in several places (a subnet is in its virtual network's body and is its own resource) is counted by the definition and field, 32,589 attributes in all, where counting every path gives 43,369 ([how](docs/coverage/README.md#distinct-attributes)). The total hides what matters, so the resources are in four categories, by how much a platform team needs them (foundation: management groups, subscriptions, policy, RBAC, networking, Key Vault, identities, Log Analytics, up to a managed AKS cluster; security-adjacent: Defender, Sentinel, WAF, DDoS; application; other), and the services in three tiers ([`priority.csv`](docs/coverage/priority.csv)). The gaps in the first two, ranked, are the work queue: [`foundation.md`](docs/coverage/foundation.md).

The purple bar is Terraform's `azurerm` provider beside them, an estimate: the share of the same attributes that a writable attribute of a mapped Terraform resource matches by the lenient rule (L2, 8.2% overall), with the strict rule (L1, 7.2%) as its tick; the method and its error are in the catalog's ["Method and error"](https://github.com/highfivelabs/krm-packages/blob/13064af34996c47f1a5498bb17aca16194c4574e/docs/terraform-leverage.md#method-and-error), the data in [`inputs/terraform/`](docs/coverage/inputs/terraform/), pinned at krm-packages `13064af34996`. `azapi` is not a bar: it takes any ARM type with a free-form body, so it covers everything by construction and no attribute as a typed schema.

![Coverage by category](docs/coverage/bars/_categories.svg)

| Category | Services | Resources | Official | Ours beyond | Uncovered | Terraform (estimate) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| platform-foundation | 18 | 246 | 47.3% | 43.5% | 9.2% | ~18.7% |
| security-adjacent | 7 | 93 | 9.0% | 83.8% | 7.2% | ~11.1% |
| application | 35 | 823 | 38.3% | 39.7% | 21.9% | ~11.3% |
| other | 230 | 1,262 | 0.6% | 21.2% | 78.2% | ~3.9% |

![Coverage by tier](docs/coverage/bars/_tiers.svg)

| Tier | Services | Official | Ours beyond | Uncovered | Terraform (estimate) |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1 | 17 | 45.4% | 38.2% | 16.4% | ~13.8% |
| 2 | 18 | 32.6% | 50.9% | 16.5% | ~8.2% |
| 3 | 245 | 6.7% | 24.0% | 69.4% | ~6.6% |

By service, tier first and then attributes covered (every tier 1 and 2 service, and any other with coverage; the category is the service's default, some resources differ); method, caveats and the data (service, resource and attribute level) are in [`docs/coverage/`](docs/coverage/README.md), all services in [`services.csv`](docs/coverage/services.csv).

| Tier | Service | Category | Coverage | Official | Ours beyond | Uncovered | Attributes | Paths | Terraform (estimate) |
| ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | `Microsoft.Management` | platform-foundation | ![Microsoft.Management](docs/coverage/bars/Microsoft.Management.svg) | 0.0% | 100.0% | 0.0% | 9 | 9 | ~11.1% |
| 1 | `Microsoft.Subscription` | platform-foundation | ![Microsoft.Subscription](docs/coverage/bars/Microsoft.Subscription.svg) | 60.0% | 20.0% | 20.0% | 15 | 15 | ~13.3% |
| 1 | `Microsoft.Authorization` | platform-foundation | ![Microsoft.Authorization](docs/coverage/bars/Microsoft.Authorization.svg) | 8.1% | 81.6% | 10.3% | 185 | 254 | ~25.2% |
| 1 | `Microsoft.PolicyInsights` | platform-foundation | ![Microsoft.PolicyInsights](docs/coverage/bars/Microsoft.PolicyInsights.svg) | 0.0% | 94.4% | 5.6% | 18 | 18 | ~27.8% |
| 1 | `Microsoft.Resources` | platform-foundation | ![Microsoft.Resources](docs/coverage/bars/Microsoft.Resources.svg) | 2.5% | 66.1% | 31.4% | 121 | 144 | ~12.5% |
| 1 | `Microsoft.Consumption` | platform-foundation | ![Microsoft.Consumption](docs/coverage/bars/Microsoft.Consumption.svg) | 0.0% | 100.0% | 0.0% | 26 | 26 | ~92.3% |
| 1 | `Microsoft.CostManagement` | platform-foundation | ![Microsoft.CostManagement](docs/coverage/bars/Microsoft.CostManagement.svg) | 0.0% | 99.2% | 0.8% | 127 | 127 | ~27.6% |
| 1 | `Microsoft.Insights` | platform-foundation | ![Microsoft.Insights](docs/coverage/bars/Microsoft.Insights.svg) | 73.5% | 17.6% | 8.8% | 544 | 552 | ~33.3% |
| 1 | `Microsoft.Network` | platform-foundation | ![Microsoft.Network](docs/coverage/bars/Microsoft.Network.svg) | 45.4% | 37.7% | 16.9% | 2101 | 5326 | ~9.0% |
| 1 | `Microsoft.KeyVault` | platform-foundation | ![Microsoft.KeyVault](docs/coverage/bars/Microsoft.KeyVault.svg) | 43.0% | 49.0% | 8.0% | 100 | 107 | ~20.2% |
| 1 | `Microsoft.ManagedIdentity` | platform-foundation | ![Microsoft.ManagedIdentity](docs/coverage/bars/Microsoft.ManagedIdentity.svg) | 83.3% | 16.7% | 0.0% | 6 | 6 | ~100.0% |
| 1 | `Microsoft.OperationalInsights` | platform-foundation | ![Microsoft.OperationalInsights](docs/coverage/bars/Microsoft.OperationalInsights.svg) | 16.4% | 68.9% | 14.8% | 122 | 122 | ~18.0% |
| 1 | `Microsoft.OperationsManagement` | platform-foundation | ![Microsoft.OperationsManagement](docs/coverage/bars/Microsoft.OperationsManagement.svg) | 0.0% | 100.0% | 0.0% | 17 | 17 | ~35.3% |
| 1 | `Microsoft.Monitor` | platform-foundation | ![Microsoft.Monitor](docs/coverage/bars/Microsoft.Monitor.svg) | 2.7% | 47.3% | 50.0% | 110 | 138 | ~1.4% |
| 1 | `Microsoft.ContainerService` | platform-foundation | ![Microsoft.ContainerService](docs/coverage/bars/Microsoft.ContainerService.svg) | 67.6% | 8.1% | 24.3% | 593 | 682 | ~19.4% |
| 1 | `Microsoft.KubernetesConfiguration` | platform-foundation | ![Microsoft.KubernetesConfiguration](docs/coverage/bars/Microsoft.KubernetesConfiguration.svg) | 73.0% | 13.9% | 13.1% | 122 | 122 | ~31.1% |
| 1 | `Microsoft.ContainerRegistry` | platform-foundation | ![Microsoft.ContainerRegistry](docs/coverage/bars/Microsoft.ContainerRegistry.svg) | 25.8% | 71.1% | 3.1% | 128 | 128 | ~25.0% |

<details><summary>Tier 2: 18 services</summary>

| Tier | Service | Category | Coverage | Official | Ours beyond | Uncovered | Attributes | Paths | Terraform (estimate) |
| ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 2 | `Microsoft.Security` | security-adjacent | ![Microsoft.Security](docs/coverage/bars/Microsoft.Security.svg) | 0.0% | 96.8% | 3.2% | 380 | 400 | ~3.5% |
| 2 | `Microsoft.SecurityInsights` | security-adjacent | ![Microsoft.SecurityInsights](docs/coverage/bars/Microsoft.SecurityInsights.svg) | 0.0% | 93.0% | 7.0% | 373 | 393 | ~8.9% |
| 2 | `Microsoft.Purview` | security-adjacent | ![Microsoft.Purview](docs/coverage/bars/Microsoft.Purview.svg) | 0.0% | 95.2% | 4.8% | 21 | 21 | ~19.0% |
| 2 | `Microsoft.HardwareSecurityModules` | security-adjacent | ![Microsoft.HardwareSecurityModules](docs/coverage/bars/Microsoft.HardwareSecurityModules.svg) | 0.0% | 95.7% | 4.3% | 23 | 23 | ~30.4% |
| 2 | `Microsoft.Storage` | application | ![Microsoft.Storage](docs/coverage/bars/Microsoft.Storage.svg) | 61.4% | 36.1% | 2.5% | 321 | 336 | ~7.1% |
| 2 | `Microsoft.Compute` | application | ![Microsoft.Compute](docs/coverage/bars/Microsoft.Compute.svg) | 50.3% | 31.2% | 18.5% | 891 | 1458 | ~12.8% |
| 2 | `Microsoft.Web` | application | ![Microsoft.Web](docs/coverage/bars/Microsoft.Web.svg) | 33.5% | 37.1% | 29.4% | 933 | 1932 | ~1.1% |
| 2 | `Microsoft.App` | application | ![Microsoft.App](docs/coverage/bars/Microsoft.App.svg) | 49.3% | 36.4% | 14.3% | 525 | 616 | ~10.6% |
| 2 | `Microsoft.Sql` | application | ![Microsoft.Sql](docs/coverage/bars/Microsoft.Sql.svg) | 46.4% | 29.5% | 24.1% | 481 | 539 | ~17.6% |
| 2 | `Microsoft.DocumentDB` | application | ![Microsoft.DocumentDB](docs/coverage/bars/Microsoft.DocumentDB.svg) | 49.5% | 28.1% | 22.4% | 469 | 554 | ~4.2% |
| 2 | `Microsoft.DBforPostgreSQL` | application | ![Microsoft.DBforPostgreSQL](docs/coverage/bars/Microsoft.DBforPostgreSQL.svg) | 41.8% | 25.4% | 32.8% | 134 | 135 | ~8.3% |
| 2 | `Microsoft.CognitiveServices` | application | ![Microsoft.CognitiveServices](docs/coverage/bars/Microsoft.CognitiveServices.svg) | 31.4% | 64.0% | 4.5% | 242 | 338 | ~14.8% |
| 2 | `Microsoft.Cache` | application | ![Microsoft.Cache](docs/coverage/bars/Microsoft.Cache.svg) | 80.4% | 6.2% | 13.4% | 97 | 97 | ~34.0% |
| 2 | `Microsoft.AppConfiguration` | application | ![Microsoft.AppConfiguration](docs/coverage/bars/Microsoft.AppConfiguration.svg) | 88.9% | 11.1% | 0.0% | 27 | 27 | ~14.8% |
| 2 | `Microsoft.RecoveryServices` | application | ![Microsoft.RecoveryServices](docs/coverage/bars/Microsoft.RecoveryServices.svg) | 0.0% | 84.1% | 15.9% | 709 | 821 | ~0.6% |
| 2 | `Microsoft.Maintenance` | application | ![Microsoft.Maintenance](docs/coverage/bars/Microsoft.Maintenance.svg) | 0.0% | 100.0% | 0.0% | 28 | 28 | ~32.1% |
| 2 | `Microsoft.DevTestLab` | application | ![Microsoft.DevTestLab](docs/coverage/bars/Microsoft.DevTestLab.svg) | 0.0% | 100.0% | 0.0% | 227 | 321 | ~17.1% |
| 2 | `Microsoft.AlertsManagement` | other | ![Microsoft.AlertsManagement](docs/coverage/bars/Microsoft.AlertsManagement.svg) | 46.4% | 26.1% | 27.5% | 69 | 69 | ~30.4% |

</details>

<details><summary>Tier 3: 89 services</summary>

| Tier | Service | Category | Coverage | Official | Ours beyond | Uncovered | Attributes | Paths | Terraform (estimate) |
| ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 3 | `Microsoft.ServiceBus` | application | ![Microsoft.ServiceBus](docs/coverage/bars/Microsoft.ServiceBus.svg) | 72.0% | 11.2% | 16.8% | 107 | 113 | ~37.2% |
| 3 | `Microsoft.EventHub` | application | ![Microsoft.EventHub](docs/coverage/bars/Microsoft.EventHub.svg) | 51.2% | 32.6% | 16.3% | 86 | 91 | ~17.6% |
| 3 | `Microsoft.EventGrid` | application | ![Microsoft.EventGrid](docs/coverage/bars/Microsoft.EventGrid.svg) | 54.5% | 39.2% | 6.2% | 176 | 475 | ~13.3% |
| 3 | `Microsoft.ApiManagement` | application | ![Microsoft.ApiManagement](docs/coverage/bars/Microsoft.ApiManagement.svg) | 39.3% | 21.4% | 39.3% | 562 | 1078 | ~43.7% |
| 3 | `Microsoft.Cdn` | application | ![Microsoft.Cdn](docs/coverage/bars/Microsoft.Cdn.svg) | 58.1% | 15.7% | 26.2% | 210 | 250 | ~15.2% |
| 3 | `Microsoft.DBforMySQL` | application | ![Microsoft.DBforMySQL](docs/coverage/bars/Microsoft.DBforMySQL.svg) | 50.5% | 3.6% | 45.9% | 111 | 111 | ~22.5% |
| 3 | `Microsoft.ContainerInstance` | application | ![Microsoft.ContainerInstance](docs/coverage/bars/Microsoft.ContainerInstance.svg) | 51.9% | 40.7% | 7.4% | 162 | 297 | ~16.8% |
| 3 | `Microsoft.SignalRService` | application | ![Microsoft.SignalRService](docs/coverage/bars/Microsoft.SignalRService.svg) | 42.7% | 57.3% | 0.0% | 117 | 123 | ~9.8% |
| 3 | `Microsoft.Kusto` | application | ![Microsoft.Kusto](docs/coverage/bars/Microsoft.Kusto.svg) | 51.1% | 34.0% | 14.9% | 94 | 94 | ~34.0% |
| 3 | `Microsoft.DataFactory` | application | ![Microsoft.DataFactory](docs/coverage/bars/Microsoft.DataFactory.svg) | 8.8% | 34.9% | 56.3% | 284 | 307 | ~5.9% |
| 3 | `Microsoft.Synapse` | application | ![Microsoft.Synapse](docs/coverage/bars/Microsoft.Synapse.svg) | 21.8% | 43.3% | 34.8% | 293 | 297 | ~18.2% |
| 3 | `Microsoft.MachineLearningServices` | application | ![Microsoft.MachineLearningServices](docs/coverage/bars/Microsoft.MachineLearningServices.svg) | 15.5% | 39.9% | 44.5% | 701 | 1078 | ~0.0% |
| 3 | `Microsoft.DataProtection` | application | ![Microsoft.DataProtection](docs/coverage/bars/Microsoft.DataProtection.svg) | 72.1% | 8.7% | 19.2% | 104 | 104 | ~5.8% |
| 3 | `Microsoft.Batch` | application | ![Microsoft.Batch](docs/coverage/bars/Microsoft.Batch.svg) | 11.3% | 84.7% | 4.0% | 177 | 185 | ~36.2% |
| 3 | `Microsoft.Logic` | application | ![Microsoft.Logic](docs/coverage/bars/Microsoft.Logic.svg) | 0.0% | 93.8% | 6.2% | 421 | 688 | ~6.7% |
| 3 | `Microsoft.Devices` | application | ![Microsoft.Devices](docs/coverage/bars/Microsoft.Devices.svg) | 61.7% | 23.4% | 14.9% | 154 | 162 | ~0.0% |
| 3 | `Microsoft.NotificationHubs` | application | ![Microsoft.NotificationHubs](docs/coverage/bars/Microsoft.NotificationHubs.svg) | 90.7% | 2.7% | 6.7% | 75 | 98 | ~13.3% |
| 3 | `Microsoft.ServiceLinker` | application | ![Microsoft.ServiceLinker](docs/coverage/bars/Microsoft.ServiceLinker.svg) | 87.0% | 0.0% | 13.0% | 54 | 190 | ~0.0% |
| 3 | `Microsoft.RedHatOpenShift` | application | ![Microsoft.RedHatOpenShift](docs/coverage/bars/Microsoft.RedHatOpenShift.svg) | 94.7% | 0.0% | 5.3% | 114 | 114 | ~14.9% |
| 3 | `Microsoft.ServiceFabric` | other | ![Microsoft.ServiceFabric](docs/coverage/bars/Microsoft.ServiceFabric.svg) | 0.0% | 99.3% | 0.7% | 410 | 424 | ~9.9% |
| 3 | `Microsoft.AzureStackHCI` | other | ![Microsoft.AzureStackHCI](docs/coverage/bars/Microsoft.AzureStackHCI.svg) | 0.0% | 51.8% | 48.2% | 596 | 642 | ~10.3% |
| 3 | `Oracle.Database` | other | ![Oracle.Database](docs/coverage/bars/Oracle.Database.svg) | 0.0% | 99.7% | 0.3% | 310 | 310 | ~20.3% |
| 3 | `Microsoft.AzureFleet` | other | ![Microsoft.AzureFleet](docs/coverage/bars/Microsoft.AzureFleet.svg) | 0.0% | 99.5% | 0.5% | 198 | 346 | ~0.0% |
| 3 | `Microsoft.NetApp` | other | ![Microsoft.NetApp](docs/coverage/bars/Microsoft.NetApp.svg) | 0.0% | 87.9% | 12.1% | 214 | 295 | ~22.4% |
| 3 | `Microsoft.DesktopVirtualization` | other | ![Microsoft.DesktopVirtualization](docs/coverage/bars/Microsoft.DesktopVirtualization.svg) | 0.0% | 88.0% | 12.0% | 200 | 241 | ~17.0% |
| 3 | `Microsoft.Automation` | other | ![Microsoft.Automation](docs/coverage/bars/Microsoft.Automation.svg) | 0.0% | 85.9% | 14.1% | 177 | 207 | ~30.9% |
| 3 | `PaloAltoNetworks.Cloudngfw` | other | ![PaloAltoNetworks.Cloudngfw](docs/coverage/bars/PaloAltoNetworks.Cloudngfw.svg) | 0.0% | 90.2% | 9.8% | 132 | 214 | ~27.1% |
| 3 | `Microsoft.AVS` | other | ![Microsoft.AVS](docs/coverage/bars/Microsoft.AVS.svg) | 0.0% | 84.9% | 15.1% | 139 | 144 | ~0.0% |
| 3 | `Microsoft.SqlVirtualMachine` | other | ![Microsoft.SqlVirtualMachine](docs/coverage/bars/Microsoft.SqlVirtualMachine.svg) | 0.0% | 100.0% | 0.0% | 116 | 116 | ~18.1% |
| 3 | `Microsoft.HybridCompute` | other | ![Microsoft.HybridCompute](docs/coverage/bars/Microsoft.HybridCompute.svg) | 0.0% | 90.5% | 9.5% | 116 | 135 | ~4.4% |
| 3 | `Microsoft.ScVmm` | other | ![Microsoft.ScVmm](docs/coverage/bars/Microsoft.ScVmm.svg) | 0.0% | 94.6% | 5.4% | 92 | 92 | ~0.0% |
| 3 | `Microsoft.DevCenter` | other | ![Microsoft.DevCenter](docs/coverage/bars/Microsoft.DevCenter.svg) | 0.0% | 80.8% | 19.2% | 99 | 114 | ~21.9% |
| 3 | `Microsoft.Databricks` | other | ![Microsoft.Databricks](docs/coverage/bars/Microsoft.Databricks.svg) | 0.0% | 92.9% | 7.1% | 85 | 85 | ~12.9% |
| 3 | `Microsoft.VirtualMachineImages` | other | ![Microsoft.VirtualMachineImages](docs/coverage/bars/Microsoft.VirtualMachineImages.svg) | 0.0% | 100.0% | 0.0% | 76 | 76 | ~0.0% |
| 3 | `Microsoft.StreamAnalytics` | other | ![Microsoft.StreamAnalytics](docs/coverage/bars/Microsoft.StreamAnalytics.svg) | 0.0% | 97.4% | 2.6% | 76 | 122 | ~5.7% |
| 3 | `Microsoft.HybridContainerService` | other | ![Microsoft.HybridContainerService](docs/coverage/bars/Microsoft.HybridContainerService.svg) | 0.0% | 91.2% | 8.8% | 80 | 80 | ~0.0% |
| 3 | `Microsoft.StorageMover` | other | ![Microsoft.StorageMover](docs/coverage/bars/Microsoft.StorageMover.svg) | 0.0% | 98.5% | 1.5% | 65 | 65 | ~6.2% |
| 3 | `Microsoft.HealthcareApis` | other | ![Microsoft.HealthcareApis](docs/coverage/bars/Microsoft.HealthcareApis.svg) | 0.0% | 64.5% | 35.5% | 93 | 101 | ~11.9% |
| 3 | `Microsoft.Solutions` | other | ![Microsoft.Solutions](docs/coverage/bars/Microsoft.Solutions.svg) | 0.0% | 100.0% | 0.0% | 58 | 64 | ~14.1% |
| 3 | `Microsoft.DevOpsInfrastructure` | other | ![Microsoft.DevOpsInfrastructure](docs/coverage/bars/Microsoft.DevOpsInfrastructure.svg) | 0.0% | 98.1% | 1.9% | 52 | 52 | ~0.0% |
| 3 | `Microsoft.Dashboard` | other | ![Microsoft.Dashboard](docs/coverage/bars/Microsoft.Dashboard.svg) | 0.0% | 94.0% | 6.0% | 50 | 50 | ~40.0% |
| 3 | `Microsoft.ApiCenter` | other | ![Microsoft.ApiCenter](docs/coverage/bars/Microsoft.ApiCenter.svg) | 0.0% | 97.8% | 2.2% | 45 | 45 | ~0.0% |
| 3 | `Microsoft.Elastic` | other | ![Microsoft.Elastic](docs/coverage/bars/Microsoft.Elastic.svg) | 0.0% | 91.1% | 8.9% | 45 | 51 | ~0.0% |
| 3 | `Microsoft.StorageCache` | other | ![Microsoft.StorageCache](docs/coverage/bars/Microsoft.StorageCache.svg) | 0.0% | 39.4% | 60.6% | 104 | 104 | ~6.7% |
| 3 | `Dynatrace.Observability` | other | ![Dynatrace.Observability](docs/coverage/bars/Dynatrace.Observability.svg) | 0.0% | 95.1% | 4.9% | 41 | 55 | ~18.2% |
| 3 | `NewRelic.Observability` | other | ![NewRelic.Observability](docs/coverage/bars/NewRelic.Observability.svg) | 0.0% | 92.9% | 7.1% | 42 | 53 | ~7.5% |
| 3 | `Microsoft.DigitalTwins` | other | ![Microsoft.DigitalTwins](docs/coverage/bars/Microsoft.DigitalTwins.svg) | 0.0% | 97.4% | 2.6% | 39 | 44 | ~6.8% |
| 3 | `Microsoft.Datadog` | other | ![Microsoft.Datadog](docs/coverage/bars/Microsoft.Datadog.svg) | 0.0% | 78.7% | 21.3% | 47 | 62 | ~6.5% |
| 3 | `Microsoft.AAD` | other | ![Microsoft.AAD](docs/coverage/bars/Microsoft.AAD.svg) | 0.0% | 82.9% | 17.1% | 41 | 41 | ~0.0% |
| 3 | `Microsoft.ElasticSan` | other | ![Microsoft.ElasticSan](docs/coverage/bars/Microsoft.ElasticSan.svg) | 0.0% | 97.0% | 3.0% | 33 | 33 | ~12.1% |
| 3 | `Nginx.NginxPlus` | other | ![Nginx.NginxPlus](docs/coverage/bars/Nginx.NginxPlus.svg) | 0.0% | 84.2% | 15.8% | 38 | 38 | ~31.6% |
| 3 | `Microsoft.DatabaseWatcher` | other | ![Microsoft.DatabaseWatcher](docs/coverage/bars/Microsoft.DatabaseWatcher.svg) | 84.8% | 0.0% | 15.2% | 33 | 33 | ~0.0% |
| 3 | `Microsoft.Kubernetes` | other | ![Microsoft.Kubernetes](docs/coverage/bars/Microsoft.Kubernetes.svg) | 0.0% | 89.3% | 10.7% | 28 | 28 | ~0.0% |
| 3 | `Microsoft.StorageSync` | other | ![Microsoft.StorageSync](docs/coverage/bars/Microsoft.StorageSync.svg) | 0.0% | 65.8% | 34.2% | 38 | 38 | ~23.7% |
| 3 | `Microsoft.ServiceNetworking` | other | ![Microsoft.ServiceNetworking](docs/coverage/bars/Microsoft.ServiceNetworking.svg) | 0.0% | 100.0% | 0.0% | 24 | 24 | ~0.0% |
| 3 | `Microsoft.Chaos` | other | ![Microsoft.Chaos](docs/coverage/bars/Microsoft.Chaos.svg) | 0.0% | 84.6% | 15.4% | 26 | 26 | ~19.2% |
| 3 | `microsoft.aadiam` | other | ![microsoft.aadiam](docs/coverage/bars/microsoft.aadiam.svg) | 0.0% | 87.5% | 12.5% | 24 | 24 | ~0.0% |
| 3 | `Microsoft.Relay` | other | ![Microsoft.Relay](docs/coverage/bars/Microsoft.Relay.svg) | 0.0% | 95.5% | 4.5% | 22 | 28 | ~17.9% |
| 3 | `Microsoft.DataShare` | other | ![Microsoft.DataShare](docs/coverage/bars/Microsoft.DataShare.svg) | 0.0% | 57.1% | 42.9% | 35 | 35 | ~14.3% |
| 3 | `Microsoft.HybridConnectivity` | other | ![Microsoft.HybridConnectivity](docs/coverage/bars/Microsoft.HybridConnectivity.svg) | 0.0% | 100.0% | 0.0% | 20 | 20 | ~0.0% |
| 3 | `Microsoft.StandbyPool` | other | ![Microsoft.StandbyPool](docs/coverage/bars/Microsoft.StandbyPool.svg) | 0.0% | 100.0% | 0.0% | 20 | 20 | ~30.0% |
| 3 | `Microsoft.DeviceUpdate` | other | ![Microsoft.DeviceUpdate](docs/coverage/bars/Microsoft.DeviceUpdate.svg) | 0.0% | 40.4% | 59.6% | 47 | 52 | ~13.5% |
| 3 | `Microsoft.ManagedServices` | other | ![Microsoft.ManagedServices](docs/coverage/bars/Microsoft.ManagedServices.svg) | 0.0% | 100.0% | 0.0% | 19 | 19 | ~0.0% |
| 3 | `Microsoft.AnalysisServices` | other | ![Microsoft.AnalysisServices](docs/coverage/bars/Microsoft.AnalysisServices.svg) | 0.0% | 100.0% | 0.0% | 18 | 18 | ~22.2% |
| 3 | `Microsoft.ConfidentialLedger` | other | ![Microsoft.ConfidentialLedger](docs/coverage/bars/Microsoft.ConfidentialLedger.svg) | 0.0% | 64.3% | 35.7% | 28 | 28 | ~10.7% |
| 3 | `Microsoft.FileShares` | other | ![Microsoft.FileShares](docs/coverage/bars/Microsoft.FileShares.svg) | 0.0% | 94.7% | 5.3% | 19 | 19 | ~5.3% |
| 3 | `Microsoft.Attestation` | other | ![Microsoft.Attestation](docs/coverage/bars/Microsoft.Attestation.svg) | 0.0% | 68.0% | 32.0% | 25 | 25 | ~8.0% |
| 3 | `Microsoft.Portal` | other | ![Microsoft.Portal](docs/coverage/bars/Microsoft.Portal.svg) | 58.6% | 0.0% | 41.4% | 29 | 37 | ~5.4% |
| 3 | `Qumulo.Storage` | other | ![Qumulo.Storage](docs/coverage/bars/Qumulo.Storage.svg) | 0.0% | 100.0% | 0.0% | 17 | 17 | ~23.5% |
| 3 | `Microsoft.Communication` | other | ![Microsoft.Communication](docs/coverage/bars/Microsoft.Communication.svg) | 60.0% | 0.0% | 40.0% | 25 | 25 | ~28.0% |
| 3 | `Microsoft.Maps` | other | ![Microsoft.Maps](docs/coverage/bars/Microsoft.Maps.svg) | 0.0% | 83.3% | 16.7% | 18 | 18 | ~22.2% |
| 3 | `Microsoft.PowerBIDedicated` | other | ![Microsoft.PowerBIDedicated](docs/coverage/bars/Microsoft.PowerBIDedicated.svg) | 0.0% | 100.0% | 0.0% | 14 | 14 | ~28.6% |
| 3 | `Microsoft.GuestConfiguration` | other | ![Microsoft.GuestConfiguration](docs/coverage/bars/Microsoft.GuestConfiguration.svg) | 0.0% | 76.5% | 23.5% | 17 | 17 | ~5.9% |
| 3 | `Microsoft.Search` | other | ![Microsoft.Search](docs/coverage/bars/Microsoft.Search.svg) | 39.4% | 0.0% | 60.6% | 33 | 33 | ~21.2% |
| 3 | `Microsoft.VideoIndexer` | other | ![Microsoft.VideoIndexer](docs/coverage/bars/Microsoft.VideoIndexer.svg) | 0.0% | 92.9% | 7.1% | 14 | 18 | ~22.2% |
| 3 | `Microsoft.LoadTestService` | other | ![Microsoft.LoadTestService](docs/coverage/bars/Microsoft.LoadTestService.svg) | 0.0% | 100.0% | 0.0% | 12 | 12 | ~66.7% |
| 3 | `Microsoft.DurableTask` | other | ![Microsoft.DurableTask](docs/coverage/bars/Microsoft.DurableTask.svg) | 0.0% | 84.6% | 15.4% | 13 | 13 | ~0.0% |
| 3 | `Microsoft.StorageActions` | other | ![Microsoft.StorageActions](docs/coverage/bars/Microsoft.StorageActions.svg) | 0.0% | 100.0% | 0.0% | 11 | 15 | ~0.0% |
| 3 | `Microsoft.CodeSigning` | other | ![Microsoft.CodeSigning](docs/coverage/bars/Microsoft.CodeSigning.svg) | 0.0% | 100.0% | 0.0% | 10 | 10 | ~30.0% |
| 3 | `Microsoft.ExtendedLocation` | other | ![Microsoft.ExtendedLocation](docs/coverage/bars/Microsoft.ExtendedLocation.svg) | 0.0% | 90.9% | 9.1% | 11 | 11 | ~81.8% |
| 3 | `Microsoft.HealthBot` | other | ![Microsoft.HealthBot](docs/coverage/bars/Microsoft.HealthBot.svg) | 0.0% | 100.0% | 0.0% | 9 | 9 | ~0.0% |
| 3 | `Microsoft.NetworkFunction` | other | ![Microsoft.NetworkFunction](docs/coverage/bars/Microsoft.NetworkFunction.svg) | 0.0% | 90.0% | 10.0% | 10 | 10 | ~20.0% |
| 3 | `Microsoft.StorageDiscovery` | other | ![Microsoft.StorageDiscovery](docs/coverage/bars/Microsoft.StorageDiscovery.svg) | 0.0% | 100.0% | 0.0% | 9 | 9 | ~100.0% |
| 3 | `Microsoft.HealthDataAIServices` | other | ![Microsoft.HealthDataAIServices](docs/coverage/bars/Microsoft.HealthDataAIServices.svg) | 0.0% | 88.9% | 11.1% | 9 | 9 | ~0.0% |
| 3 | `Microsoft.IoTCentral` | other | ![Microsoft.IoTCentral](docs/coverage/bars/Microsoft.IoTCentral.svg) | 0.0% | 100.0% | 0.0% | 7 | 7 | ~0.0% |
| 3 | `Microsoft.ResourceConnector` | other | ![Microsoft.ResourceConnector](docs/coverage/bars/Microsoft.ResourceConnector.svg) | 0.0% | 100.0% | 0.0% | 7 | 7 | ~57.1% |
| 3 | `Microsoft.Quota` | other | ![Microsoft.Quota](docs/coverage/bars/Microsoft.Quota.svg) | 75.0% | 0.0% | 25.0% | 8 | 8 | ~0.0% |
| 3 | `Microsoft.Fabric` | other | ![Microsoft.Fabric](docs/coverage/bars/Microsoft.Fabric.svg) | 0.0% | 100.0% | 0.0% | 5 | 5 | ~100.0% |
| 3 | `Microsoft.GraphServices` | other | ![Microsoft.GraphServices](docs/coverage/bars/Microsoft.GraphServices.svg) | 0.0% | 100.0% | 0.0% | 3 | 3 | ~33.3% |

</details>

156 other services in the specs have no coverage from either and are in tier 3.
<!-- coverage:end -->

**Where each kind is tested, beside Crossplane's Upjet** (HFL-701): the
per-kind ledger is [`docs/coverage/upjet-ledger.csv`](docs/coverage/upjet-ledger.csv)
(the fake cloud's conformance test or a kind's own test, Upjet's
resource and whether its maintainers tested it); the Upjet facts and what
they found are in [docs/coverage/README.md, "Upjet"](docs/coverage/README.md#upjet).

<!-- upjet-summary:start -->
296 of our 1068 kinds have an Upjet resource (61 of them untested by Upjet's maintainers); 89 Upjet hand examples run on the fake cloud for 83 kinds; 88 of Upjet's references on our kinds are references here and 327 are the owner, 2 are strings here (0 kept on purpose); 49 resources Upjet has are served neither by ASO nor here ([`upjet-gaps.csv`](docs/coverage/upjet-gaps.csv)).
<!-- upjet-summary:end -->

## Where it sits

| | ASO | here |
| --- | --- | --- |
| API groups | `<service>.azure.com` | `<service>.azure.hfl.dev` |
| Process | ASO's controller manager | our manager, in ASO's namespace, under its own service account |
| Reconciler | ASO's generic reconciler | the same, imported unchanged |
| Credentials | `aso-controller-settings`, a namespace's `aso-credential`, `serviceoperator.azure.com/credential-from` | the same, read by ASO's own credential provider |

The groups never clash with ASO's, so both install on one cluster. Our kinds
name ASO kinds as owners: a `User`'s `spec.owner` is an ASO
`dbforpostgresql.azure.com` `FlexibleServer` in the same namespace, a
`VaultSecret`'s and a `VaultCertificate`'s is an ASO `keyvault.azure.com`
`Vault`, a `ManagementLock`'s
any ASO resource (or an ARM ID). ASO's annotations
mean what they mean in ASO (`serviceoperator.azure.com/reconcile-policy`,
`.../credential-from`), and the conditions are ASO's.

```yaml
apiVersion: dbforpostgresql.azure.hfl.dev/v1
kind: User
metadata:
  name: orders-api            # the role name, or set spec.azureName
spec:
  owner:
    name: orders-db           # an ASO FlexibleServer
  aadUser:
    serverAdminUsername: aso-admin   # the server's Entra admin = ASO's identity here
  roles: [app_readers]
  databasePrivileges:
    orders: [CONNECT, CREATE]
  schemaPrivileges:           # per database, per schema
    orders:
      public: [USAGE]
  defaultPrivileges:          # on tables orders-migrator creates later
  - database: orders
    schema: public
    forRole: orders-migrator
    objectType: tables
    privileges: [SELECT, INSERT, UPDATE, DELETE]
  ownedDatabases: [orders]    # on delete, orders goes to hfl_owner (NOLOGIN)
---
apiVersion: keyvault.azure.hfl.dev/v1
kind: VaultSecret
metadata:
  name: orders-db-url
spec:
  owner:
    name: orders-vault        # an ASO Vault
  value:
    name: orders-config       # a Kubernetes Secret in this namespace
    key: url
  deleteMode: delete          # detach (default), delete or disable
---
apiVersion: keyvault.azure.hfl.dev/v1
kind: VaultCertificate
metadata:
  name: orders-tls            # the certificate's (and its secret's) name
spec:
  owner:
    name: orders-vault        # an ASO Vault
  certificate: {name: orders-tls, key: tls.crt}   # e.g. cert-manager's Secret
  privateKey: {name: orders-tls, key: tls.key}
  deleteMode: delete
---
apiVersion: authorization.azure.hfl.dev/v20200501
kind: ManagementLock
metadata:
  name: keep-orders           # the lock's name, or set spec.azureName
spec:
  owner:                      # an ASO resource the manager reads, or {armId: /subscriptions/...}
    group: resources.azure.com
    kind: ResourceGroup
    name: orders-rg
  level: CanNotDelete         # or ReadOnly
  notes: production data
---
apiVersion: web.azure.hfl.dev/v20260715
kind: SitesConfigAppSettings  # the app's whole set of app settings
metadata:
  name: orders-web-settings
spec:
  owner:
    name: orders-web          # an ASO Site; a slot: {name, group: web.azure.hfl.dev, kind: SitesSlot}
  settings:
  - name: APPLICATIONINSIGHTS_CONNECTION_STRING
    valueFromSecret: {name: orders-insights, key: connectionString}
  - name: WEBSITE_RUN_FROM_PACKAGE
    value: "1"
```

## Identity

The manager reads ASO's settings (`aso-controller-settings`, through the
same environment variables) and uses ASO's credential provider: a
per-resource `credential-from` secret, else the namespace's `aso-credential`,
else the global credential. It runs under its own narrow service account in
ASO's namespace, and acts as exactly the Azure identity ASO would:

| ASO's credential | Extra Azure setup for this manager |
| --- | --- |
| client secret or certificate (global or per namespace) | none: the same secret |
| strict workload identity (`AZURE_WORKLOAD_IDENTITY_AUTH_MODE=strict`) | none: like ASO, it requests a token for `<namespace>/aso-workload` |
| default (relaxed) workload identity | one federated credential on the managed identity, for `system:serviceaccount:azureserviceoperator-system:aso-extensions-manager` |

For a tenant-only manager, pass `--disable-global-credential` and set
`AZURE_WORKLOAD_IDENTITY_AUTH_MODE=strict`. The flag disables operator-wide
fallback even when global credentials are configured. A resource without
its own credential or its namespace's credential then fails reconciliation.
Strict workload identity separately controls which service account supplies
the token for workload-identity Secrets.

`config/share-aso-identity` runs the manager as ASO's own service account
instead, for quick trials; it then also holds all of ASO's Kubernetes
rights. `docs/plan.md`, "Identity".

## Installing it

Beside ASO, in ASO's namespace:

```sh
ko apply -k config/default    # CRDs, the manager (azureserviceoperator-system)
```

There is no webhook: validation is CEL rules in the CRDs.

### Slots

Run as one of several *slots* (hosted Bundt's infra clusters, each with
one version of every provider), give the manager `--slot=<name>` or
`HFL_SLOT`. It then tags what it creates or adopts `hfl-dev-slot: <name>`,
labels the object `hfl.dev/slot`, and refuses (Ready False, reason
`SlotMismatch`, a Warning event, no call to Azure) to write or delete a
resource another slot's tag holds. To move an object: `reconcile-policy:
skip` on the old slot, the object on the new slot with
`hfl.dev/slot-takeover: <old slot>`, then delete the old object.
Kinds without tags are not guarded. See docs/plan.md, "Moving resources
between slots"; `task test:slot-move` runs the move against the fakes.

### Moving a resource without writing to it

The generated and hand-written kinds take the `krm.hfl.dev/` annotations
beside ASO's own `reconcile-policy`:

| Annotation | Values |
| --- | --- |
| `krm.hfl.dev/reconcile-policy` | `manage` (the default): as ASO, but no PUT when Azure already holds what the spec sets; `observe`: read only, Ready False with reason `Drifted` naming each spec field Azure holds differently, True at zero difference; `pause`: nothing is sent, not even a read |
| `krm.hfl.dev/deletion-policy` | `delete` (the default) or `abandon`; a paused or observed object is never deleted in Azure |

A value it does not know sends nothing and holds the deletion (reason
`InvalidAnnotation`). To move a resource: `pause` and `abandon` the old
object and delete it; create the new one with `observe` and the same spec;
when it is Ready, remove the annotation. Nothing is written to Azure at any
step when the resource's desired state can be read and already matches.
See docs/plan.md, "Moving a resource between clusters".

Database users publish `status.id` using the server FQDN and role name
(PostgreSQL) or server FQDN, database and effective username (Azure SQL).
Key Vault secrets and certificates publish a versionless data-plane URL
in `status.resourceId`. Their existing `status.id` identifies the current
version. Entra directory role assignments publish the Microsoft Graph
assignment ID as `status.id`.

Database passwords are write-only. A local user applies its password on
creation and when the database target, referenced Kubernetes Secret
revision or key changes. The first managed reconcile of an existing user without an
applied revision also sets the password once. Keep the password in a
dedicated Secret if changes to unrelated keys or metadata should not
cause reapplication. Observation compares database grants and role
settings and leaves the password alone.

Before rolling back to a manager version that predates these annotations
on hand-written kinds, set ASO's
`serviceoperator.azure.com/reconcile-policy: skip` on objects that are
paused or observed. For managed objects with `deletion-policy: abandon`,
set ASO's `serviceoperator.azure.com/reconcile-policy: detach-on-delete`
so the older manager leaves the Azure resource on deletion.

### Reading Secrets

The manager reads a Secret only in the namespace of the object it
reconciles: the namespace's `aso-credential`, a
`serviceoperator.azure.com/credential-from` Secret (a name with a `/` in it
is refused) and the Secrets a kind's values name (a reference has no
namespace field). `test/e2e/secret_namespace_test.go` proves it
(`docs/plan.md` §8, question 4, answered 2026-11-16).

Its right to read them is a ClusterRole of its own,
`aso-extensions-secret-reader` (`get`, `list`, `watch`), which the default
install binds in every namespace, as ASO does: ASO's framework keeps an
informer on Secrets in every namespace the manager watches. If ASO's
`AZURE_TARGET_NAMESPACES` limits those namespaces, add the
`config/namespaced-secret-reader` component, which drops the
ClusterRoleBinding, and bind the ClusterRole in each of those namespaces:

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
- github.com/highfivelabs/aso-extensions/config/default
components:
- github.com/highfivelabs/aso-extensions/config/namespaced-secret-reader
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: aso-extensions-secret-reader, namespace: team-a}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: aso-extensions-secret-reader}
subjects:
- {kind: ServiceAccount, name: aso-extensions-manager, namespace: azureserviceoperator-system}
```

(the RoleBinding as its own file in the overlay's `resources`).

### Writing Secrets

Some kinds export keys Azure makes (an ExpressRoute circuit's service key, a
circuit or port authorization's key) to the Secret their
`operatorSpec.secrets` names, as ASO's own kinds do. The default install
lets the manager read Secrets but not write them, so such an export fails
with `forbidden` on the kind's Ready condition. To turn the export on, add
the `config/secret-writer` component to your overlay of the install:

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
- github.com/highfivelabs/aso-extensions/config/default
components:
- github.com/highfivelabs/aso-extensions/config/secret-writer
```

It grants the manager `create`, `update` and `delete` on Secrets in every
namespace (a ClusterRole and a ClusterRoleBinding, both
`aso-extensions-secret-writer`). If ASO's `AZURE_TARGET_NAMESPACES` limits
the namespaces it manages, drop the ClusterRoleBinding (a `$patch: delete`
in your overlay) and bind the same ClusterRole with a RoleBinding in each of
those namespaces:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: aso-extensions-secret-writer, namespace: team-a}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: aso-extensions-secret-writer}
subjects:
- {kind: ServiceAccount, name: aso-extensions-manager, namespace: azureserviceoperator-system}
```

`config/share-aso-identity` needs no component: ASO's account writes Secrets
already. The default stays unable to write Secrets (`docs/plan.md` §8,
question 9, answered 2026-11-10); the component is also what a kind's
`operatorSpec.secretExpressions` needs.

ConfigMaps need no component: the default install lets the manager create
and update them, so a kind's `operatorSpec.configMaps` and
`configMapExpressions` (a policy assignment's identity principal, say) are
written as ASO writes them, owned by the object.

### Template deployments

**Prefer a `DeploymentStack`.** A stack is the declarative form of a
template: Azure tracks the resources it makes and deletes or detaches them
when they leave the template (`actionOnUnmanage`), with deny settings. A
`TemplateDeployment` (`Microsoft.Resources/deployments`, Terraform's
`azurerm_resource_group_template_deployment` and
`azurerm_subscription_template_deployment`) is one run of a template, for
what a stack cannot do. Its guardrails (`docs/plan.md` f99):

- **The template runs once per change of the spec.** A deployment's PUT
  runs its template, and ASO PUTs on every resync. Each PUT tags the
  deployment record with a hash of the spec (`aso-extensions-spec`; the
  spec without `operatorSpec`); once the record holds a finished run of
  that spec, succeeded or failed, the resync, a restart of the manager, a
  record pruned from the history (Azure keeps 800 per scope) and an object
  made again with the same spec (after `detach-on-delete`, a migration or
  a restore) send no PUT. To run the same template again, change the spec:
  a tag such as `rerun: "2"` is enough. An annotation is not, nor is a
  change to `operatorSpec`.
- **A failed run is not retried.** `DeploymentFailed` and a template Azure
  refuses at validation are fatal on the Ready condition; the run waits for
  a spec change. Throttling, conflicts and server errors at submission
  still retry. While `reconcile-policy: skip` is set, ASO marks the object
  Ready from the record, failed or not.
- **No `mode: Complete`, no `onErrorDeployment`.** The CRD refuses both.
  Complete deletes every resource in the resource group that the template
  does not name; onErrorDeployment runs another deployment's template.
- **Deleting the object deletes the record only.** The resources the run
  made stay in Azure; `reconcile-policy: detach-on-delete` keeps the record
  too. To delete what a template made, use a `DeploymentStack`.
- **The template is free-form.** `template` (inline JSON) or
  `templateLink.reference` (a `TemplateSpecsVersion`, by object or ARM ID);
  a `templateLink.uri` can change without the spec changing, so it does
  not run again by itself. `parameters` are plain text in the object and in
  the deployment's history: give a secret as a Key Vault reference
  (`reference.keyVault.reference`, `secretName`). `debugSetting` writes
  the request and response, parameters included, into the deployment's
  operations.
- **Outputs** are written on every reconcile, a run or not, so a ConfigMap
  or Secret that could not be written after a run is written later without
  running the template again. They are in `status.properties.outputs` (secure outputs never are;
  Azure does not return them), and into a ConfigMap or Secret with
  `operatorSpec.configMapExpressions` or `secretExpressions`, for example
  `value: string(self.status.properties.outputs.endpoint.value)` (patch
  0062 lets a CEL expression reach into a free-form status property).
- A location is required away from a resource group (a subscription, a
  management group, the tenant): Azure keeps the deployment's data there.
  Two objects with the same name at the same scope are the same deployment.

## Developing it

The commands are [Task](https://taskfile.dev) tasks (`brew install go-task`;
`task --list`).

```sh
task upstream      # fetch ASO at the pin (~675 MB) and apply patches/
task tools         # task upstream, and setup-envtest into bin/
task check         # pin, go.mod versions, generated files (ASO's generator is
                   # rerun: it needs the specs, hack/specs.sh), gofmt, vet,
                   # licence headers, no fake cloud in the production build, tests
task generate-arm  # rerun ASO's generator over the ARM specs (generator/)
task operator-e2e  # the install on kind with the fake cloud (tests/operator/run.sh)
```

`task test` runs the kinds end to end without Azure: a real kube-apiserver
(envtest), the manager wired as in production, azidentity's real
credentials against an in-process fake Entra, a fake Key Vault and a fake
Resource Manager over TLS, and PostgreSQL in Docker set up like a flexible
server (`docs/fake-cloud.md`).

### Run CI locally

Every workflow job's work is a `task` target or a `hack/ci/` script, so
CI runs the same way on a laptop, an offload VM or GitHub's runner:

| Workflow job | Locally |
| --- | --- |
| tools (every job) | `task tools` (its `ci:tools`: task, kind, ko, crane, kubectl, helm at `hack/ci/tools.sh`'s pins into `bin/ci`, first on every task's `PATH`) |
| hfl-ci.yml plan (inside `hack/ci/pr.sh`) | `hack/ci/select.sh plan origin/main HEAD` |
| hfl-ci.yml lint (changed packages) | `task lint BASE=origin/main` (`hack/ci/lint-packages.sh origin/main HEAD`) |
| lint-weekly.yml lint (all packages) | `task lint` |
| hfl-ci.yml check | `hack/ci/pr.sh check`: `task ci:check MODE=full` (or `MODE=groups GROUPS="..."`) |
| hfl-ci.yml e2e | `hack/ci/pr.sh e2e`: `task operator-e2e`; `task operator-e2e:debug` after a failure |
| nightly.yml full | `task tools`, `task check`, `task operator-e2e` |
| release.yml images | `task upstream`, then `task release TAG=v0.1.0` (needs registry write access) |
| hfl-ci.yml's check and e2e, as one | `task ci` (below) |

Go is go.mod's version, as `setup-go` picks it; `task ci` sets
`GOTOOLCHAIN` to it. The GitHub-only step (the nightly issue,
`hack/ci/nightly-report.sh`) has no local counterpart: `task ci`'s exit
status is the result.

Task fetches the krm-ci include (`Taskfile.yml`) into each checkout's
`.task/remote` the first time it reads the Taskfile there, through one
clone directory per user, so two `task` runs started at once in checkouts
with no cache can fail. In a new worktree, run `task ci:remote` once
before starting several tasks at once; `task ci` does it for its own
worktree. `task ci:remote-test` checks it.

### The merge gate

CI runs on GitHub for every pull request (`.github/workflows/hfl-ci.yml`,
from highfivelabs/krm-ci) on GitHub's free runners, since the repository
is public (HFL-818). **Its `ci` status is the merge gate: merge only when
`ci` is green on the pull request's head.** The same jobs can also run
before the push, on an offload Spot VM, which is optional:

```sh
task ci                                # by hand: HEAD (or SHA=..., CI_BASE=<base branch>)
task hooks; export HFL_PREPUSH_GATE=1  # opt in to running it on every push
```

`task ci` (`hack/ci/gate.sh`) checks the commit out into a temporary
worktree, makes `hfl-ci.yml`'s plan (`hack/ci/select.sh plan`, against the
merge base with `origin/main`), and runs on one VM what the plan
selects: `task tools`, then `task check` (mode full) or
`hack/ci/select.sh run GROUPS` (mode groups), then `task operator-e2e`
when the plan says `e2e=true`. A docs-only change runs nothing. The VM is
16 vCPUs and 64 GB (8 and 32 GB on a quota error, never smaller: `go vet`
needs the memory). Only the fake cloud (in process, and PostgreSQL in Docker): no credentials reach a test.

It then posts the commit status `offload/ci` (success or failure, the
machine type and the minutes; no link and no environment identifiers,
since the repository's statuses are public: the gate prints the run's
log location in the private offload bucket locally)
on the commit. The pre-push hook (`hack/hooks/pre-push`) does nothing
unless `HFL_PREPUSH_GATE=1`; with it, it runs the gate for every branch
commit pushed and refuses the push on a failure, and a commit that already
has `offload/ci` success is not run again. GitHub's `ci` runs `test` and
`e2e` whatever `offload/ci` says.

## Layout

| Path | What |
| --- | --- |
| `apis/<service>/v1/` | each hand-written kind's types |
| `apis/arm/<service>/<version>/` | the ARM kinds ASO's generator writes (never edited) |
| `generator/` | its configuration (`azure-arm.yaml`, `azure-arm/`, `specs.txt`, `external-owners.txt`) and reports |
| `config/crds/` | generated CRDs (`hack/generate.sh`) |
| `config/default/`, `config/install/`, `config/rbac/`, `config/manager/` | the install |
| `config/share-aso-identity/` | the install as ASO's own service account (opt-in) |
| `config/secret-writer/` | a component that lets the manager write the Secrets kinds export keys to (opt-in) |
| `config/fake-cloud/`, `config/test/` | tests only: the fake cloud on kind, ASO's owner CRDs |
| `pkg/reconcilers/<service>/` | each kind's reconciler |
| `pkg/keyvault/` | the Key Vault data plane client (secrets and certificates) |
| `pkg/util/postgresql/` | PostgreSQL helpers (copied from ASO and extended) |
| `pkg/controllers/`, `pkg/manager/` | registration on ASO's generic reconciler (`arm_resources_gen.go` is generated); wiring as ASO's manager |
| `pkg/fakecloud/` | tests only: fake Entra, fake Key Vault, the flexible-server stand-in |
| `cmd/manager/` | the controller manager (`-tags fakecloud` adds the test switch) |
| `cmd/fakevault/`, `cmd/fakearm/` | tests only: the fake vault and the fake Resource Manager as servers |
| `test/e2e/`, `tests/operator/` | end-to-end tests; the install on kind |
| `patches/azure-service-operator/` | our one change to the ASO checkout |
| `docs/coverage/`, `hack/coverage/` | how much of the Azure API ASO and we cover, by service, resource and attribute (generated; `hack/coverage/run.sh`) |
| `UPSTREAM.md` | the pin and what is copied from where |
| `docs/plan.md` | how ASO is built, how a kind is built here, candidates, identity, what is left |

## Licence

Apache-2.0 (`LICENSE`), like the other extension repositories (decided
2026-11-16, `docs/plan.md` §8 Q1). Files copied from ASO, and the code
ASO's generator writes, stay under ASO's MIT licence
(`LICENSE-azure-service-operator`): they keep Microsoft's copyright and
licence header and say how they were changed; see `NOTICE`.
