# ASO pin review, 2026-12-30 — HFL-1583

The pin moves from b9dcbe48feaf1173f48ab28dd5edc48b514d3f4d to
918f8b15d610f1aaf3836280fe0989c5656cae37.

## Overlap and retirement

Upstream release v2.23.0 and the new pinned API tree contain BotService (botservice/v20220915),
DefenderForStorageSetting (security/v20250601), and PostgreSQL User
aadUser and databasePrivileges. The extension copies of BotService and
DefenderForStorageSetting are deprecated in favor of the upstream API groups.
No served kind is deleted by this pin move. Migrate existing objects before
removing extension CRDs. BotService child channels and connections remain
extensions; their owner references require a separate migration.

Use upstream PostgreSQL User for Entra users and database-only privileges.
The extension User remains necessary for schema/default privileges, owned
databases, ownership reassignment and its applied-state observations.
Upstream databasePrivileges uses omitzero to distinguish omitted and empty
maps; our API and reconciliation semantics must be compared before migration.

## Copied-source review

- PostgreSQL user API/reconciler and utilities: upstream adds Entra identity
  validation before adoption/deletion, database-privilege validation and
  post-write verification, pointer role options, and pool cleanup on failed
  ping. Pool cleanup and principal inspection/ownership guards are carried here,
  including upstream helper tests and the fake list-principals function. Existing pg_roles handling already
  covers upstream’s NOLOGIN fix. Assumption for this pin refresh: retain the served API’s bool role options
  and existing omitted/empty-map semantics. A later API migration must cover
  their serialization and the upstream post-write privilege verification.
- Controller resources: PostgreSQL credential-provider wiring already exists
  here. Reflection type assertion modernization has no behavioral effect.
- Manager setup: pointer construction modernization only; no behavior to port.
- Azure SQL utilities: test loop-variable cleanup only.
- Set utilities, Entra copied files, Azure SQL reconciler, and all pin-based
  ARM YAML source paths listed in upstream.yaml: unchanged.
- Pull-request-based copies remain tied to their recorded PR heads. The
  security PR’s early pruning and resourceId handling are now in the pin;
  the duplicate patch hunks are removed.

## ARM specs

The specs pin moves from a2de2d1a53d195c987a30184b2ddd378417ff44e to
744fed9bad952c7cd30a0632d3ea15667fe62554, the new ASO commit's submodule.
Azure removed two sets of specs between them that we generate kinds from, so
`generator/kept-specs.txt` takes them from the old commit:

- Private Traffic Manager: both public preview versions withdrawn
  (Azure/azure-rest-api-specs#47972), with no replacement.
- Sovereign 2025-02-27-preview: replaced by 2026-10-31-preview.

Keeping the old specs leaves these kinds as they were. Whether to retire them
or move to the newer version is open.

## CRD changes from the newer specs

No kind, version or enum value is lost. Azure changed these in place:

- Removed fields: `spec.tags` and `status.tags` of a HorizonDB `ClustersPool`;
  `userAssignedIdentityClientId` of an Azure Files volume in
  `ContainerGroupProfile` and `NGroup`; `location` and `tags` of the three
  `WorkloadSpaces*` kinds, and `status.properties.effectiveVersion` of
  `WorkloadSpacesCapability`.
- Newly required: `spec.kind` and `spec.properties` of
  `WorkloadSpacesCapability` and `WorkloadSpacesRuntimeBinding`,
  `spec.properties` of `WorkloadSpacesRuntimeLink`, and
  `identityProfile.executionIdentity` in both variants of
  `WorkloadSpacesRuntimeBinding`.
- Narrower: `azureName` of a HorizonDB `ClustersPoolsFirewallRule` is at most
  80 characters, not 128, with a new pattern.

An object that sets a removed field loses it on its next write, and one that
lacks a newly required field is refused on its next change.

## Permissions

`aso-owner-reader` gains `get` on `botservice.azure.com` and
`security.azure.com`, the upstream groups new at this pin, so a
`ManagementLock` can be owned by their resources. The manager role is
unchanged.
