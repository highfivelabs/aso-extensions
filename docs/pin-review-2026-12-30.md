# ASO pin review, 2026-12-30 — HFL-1583

The ARM specs pin also moves to 744fed9bad952c7cd30a0632d3ea15667fe62554,
read directly from the new ASO commit’s submodule entry. Full ARM regeneration
is still required on a suitable generation machine.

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

## Verification

All 63 patch files apply and the content check passes. Shared Go module
versions match after go mod tidy. Deepcopy/CRD regeneration succeeds.
Root-module tests report 1,082 passing packages and 270 with no tests;
two integration packages cannot start envtest under the local filesystem
sandbox. The affected generator packages and coverage-tool tests pass.
Full ARM regeneration against the new specs pin, full task check, and the
kind-based operator test remain outstanding. This pin is not ready until
those checks and the copied PostgreSQL follow-up above are resolved.
