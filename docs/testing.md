# Testing

How every kind here is tested, and how that grows over time. The builder,
2026-11-11: "ensure we have a testing story and we'll test everything over
time also in parallel."

## Three layers

| Layer | What it shows | Runs | Covers |
| --- | --- | --- | --- |
| 1. Conformance (`test/e2e/arm_conformance_test.go`) | a generated kind's smallest object, owned through a parent chain, becomes Ready; the fake holds a resource of the kind's ARM type at the ID ASO wrote; a change of the tags and of one other value reaches the fake, and a next reconcile that writes again is listed; a delete deletes (or, for a kind Azure cannot delete, leaves) | `task check` (a full run; not a pull request that tests one service alone) | **every generated kind, automatically**: a new kind needs no test written for it to merge |
| 2. Kind tests (`test/e2e/arm_*_test.go`, `tests/operator/run.sh`) with fake rules (`pkg/fakecloud/arm/<area>.go`) | a kind's own behaviour as Azure documents it: references the service checks, keys Azure makes, children a parent's PUT keeps, refusals, what cannot be deleted | `task check`; `task operator-e2e` on kind | kinds with such behaviour, written when the kind has it (most of rows 1 to 14 have one); never needed only to merge a kind |
| 3. Live runs (`test/live`, `docs/live-runs.md`) | the kind against real Azure | by hand or on a schedule, never in `task check` | sampled over time, one ledger row per kind |

The fake cloud (`docs/fake-cloud.md`) is the test of record: `task check`
reaches no real Azure endpoint and needs no credential.

### Layer 1: conformance

The test reads `config/crds`, keeps the kinds whose Go types are in
`apis/arm` (the generator's), and for each builds the object from the CRD
schema alone: the required fields (an enum's first value, a string the
pattern accepts, a reference by ARM ID to a resource the fake holds, a
Secret or ConfigMap key the test makes), `location` and `tags` when the
kind has them, and an owner by ARM ID derived from the kind's ARM type and
scope (`Microsoft.Network/virtualHubs/routeTables` is owned by
`.../providers/Microsoft.Network/virtualHubs/p1`, which the test adds to
the fake with its parents; an extension resource by a resource group; a
tenant resource has none). Each kind runs in its own namespace, in
parallel.

**The update.** Once the object is Ready, one value besides the tags gets a
second value, picked from the CRD alone (a description first, then a
boolean, another free string, a number or map entry, then a pattern, date or
enum), and the API server's dry run must accept it, so a write-once value is
passed over. A value the fake already holds is passed over. When the object is then refused,
the next candidate is tried, up to six, and the refusals are listed. The fake must hold the value; where ASO lifts `properties` into the
spec, or makes a variant a field of its own, the test looks there too. A
further reconcile of the object (`operatorSpec` changed) should write nothing;
kinds with nothing to change get one too. `test/e2e/update-test.md` lists the kinds that got no
such change, with the reason, and the kinds that wrote again; the test
fails when the file is stale, and `ASO_EXT_WRITE_UPDATE_REPORT=1` writes it (a
run of every kind, without `-run` on one). It changes one value, not all of
them: a field it does not pick is not proven to be sent.

Why the listed kinds write again (HFL-1955; each repeats at every
resync, and none is a change the user made):

- `Export` and `View`: the hook that adds the latest eTag to the PUT changes
  the body's hash on every write, so the hash of the last one never matches.
- The three access review kinds and `SubscriptionTenantPolicy`: their PUT body
  is flat while Azure returns the same fields under `properties`, so the
  comparison before a PUT always finds them missing.
- API Management's notification recipients and group users (six kinds): Azure
  has only `HEAD` for them, so there is nothing to compare with.
- `WorkspacesStorageInsightConfig`: Azure never returns the storage key.
- `WorkspacesDataSource`: the fixture sends a string for the free-form
  `properties`, which the fake does not keep. Real Azure is not known to do
  this.

When the fake's rules for a kind ask for more than the smallest object (a
managed HSM's tenant, a gallery solution's name), the kind gets an entry in
`conformanceFixtures` in the same file: fields merged over the spec, a
different owner, resources to add first, or, rarely, `skip` with the
reason. An entry is a few lines; it is the only test a new kind needs.

What it cannot show: anything the fake does not check (most properties are
kept as sent), and anything Azure does that the fake does not model
(`docs/fake-cloud.md`, "Where the fakes differ from Azure"). That is layers
2 and 3.

**Upjet's hand examples (HFL-700).** `TestUpjetExamplesOnFake`
(`test/e2e/arm_upjet_examples_test.go`) runs each hand-written example of
Crossplane's provider-upjet-azure that maps onto a generated kind of ours
the same way, with the example's values merged over the smallest object
and the kind's fixture, and checks too that every string value of the
example reached the fake. The examples, their values mapped onto our CRDs,
are `docs/coverage/upjet-examples.json`, written by `hack/coverage/run.sh`
from the Upjet slice in `hack/upjet/`; what did not map, and the examples
that do not run with the reason, are in `docs/coverage/upjet-examples.csv`
and `hack/coverage/upjet.yaml` (docs/coverage/README.md, "Upjet"). An
example the fake refuses is a finding: fix the kind or the fake, or list
it there with the reason.

### Layer 2: kind tests and fake rules

Write one when a kind has behaviour beyond create, read, change and delete:
an `ARMResourceModifier` or a `KubernetesSecretExporter` in
`generator/_extensions/`, a reference the service resolves, a name that
must be a GUID, a resource Azure refuses to delete, polymorphism. The fake
rule goes in `pkg/fakecloud/arm/<area>.go` with the Azure documentation it
follows; the test names what it proves. `tests/operator/run.sh` takes one
kind per group on kind (the install and the manager's RBAC), with its `ok:`
lines in `tests/operator/required-ok.txt`.

## Live runs: real Azure, sampled

Real Azure only in the two ways `docs/live-runs.md` describes: the live
harness (PR #54), below, and the mutation matrix workflow (BND-512), which
has its own identity, resource group and approval per run
(`docs/live-runs.md`, "The mutation matrix"). For the live harness:

- **Where:** the subscription in `AZURE_SUBSCRIPTION_ID`, resource
  group `aso-extensions-live-tests` (eastus2), nothing else. The target
  list (`hack/live/targets.txt`) is a reviewed change.
- **As whom:** the app registration `aso-extensions-live-tests`
  (Contributor on that group only), through workload identity federation
  from an offload VM's Google service account: no secret, certificate or
  password exists or is accepted.
- **Opt-in:** `ASO_EXT_LIVE=create-real-azure-resources` on every run;
  the code is compiled only with `-tags live`, and `task check` only vets
  it.
- **How often:** sampled over time, not per pull request. Each run takes a
  few kinds, **cheapest first** (free resources such as settings, tags,
  policy and network manager configuration before anything billed by the
  hour; an ExpressRoute circuit or a managed HSM only when asked), sweeps
  what it made and records the result.
- **Ledger:** one row per kind in `docs/live-runs.md` (the kind, the run ID,
  the date, pass or fail and what a failure taught). A kind with no row is
  untested on real Azure, and the README says so.
- **Providers not registered:** a live test of a kind whose resource
  provider the subscription has not registered skips and names the
  provider; agents never register providers or change roles. Since
  2026-11-12 every provider the tests use is registered (register O36).
- **Actions Contributor excludes:** a test whose kind needs a
  `Microsoft.Authorization` write (a Resource Manager private link, a role
  assignment) reads the identity's permissions on the group and skips,
  naming the action, until a role grants it.
- **Scope the group cannot give:** a kind at a subscription, management
  group or tenant scope (policy definitions, Defender plans, management
  groups) needs a role the identity does not have; its live test is
  written and skips with the role it needs, until the builder decides.

## Rechecking the fake against Azure

The fake drifts from Azure as Azure changes. A periodic recheck keeps it
honest:

1. **Monthly, or when a live run fails where the fake passed:** for the
   kinds with a ledger row, the live run's requests and responses
   (`offload-artifacts/live/<run>/live.log`) are compared with what the
   fake answers for the same requests. A difference is either a fake rule
   to add (with the Azure behaviour it follows) or a line in
   `docs/fake-cloud.md`, "Where the fakes differ from Azure".
2. **When the pin moves** (a new ASO commit or specs commit): the
   conformance test runs every kind again at the new specs; a kind that
   lost its spec side or changed type fails there first.
3. The ledger's oldest rows are rerun first, so every kind is rechecked
   against Azure in turn.

## What runs where

| Command | Where | Reaches |
| --- | --- | --- |
| `task check` | an offload Spot VM or CI | the fakes only |
| `task test:pkgs PKGS=./test/e2e RUN=TestGeneratedKindsConformance` | an offload Spot VM | the fakes only (layer 1 alone, about a minute after the build) |
| `task test:slot-move` | anywhere `task test` runs (it is part of it) | the fakes only: two managers as two slots (docs/plan.md, "Moving resources between slots") |
| `task operator-e2e` | an offload Spot VM | the fakes on kind |
| `task test-live TESTS=...` | an offload VM with the live service account | the live group only |
