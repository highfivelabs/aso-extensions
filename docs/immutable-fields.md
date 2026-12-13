# Immutable fields in Azure Service Operator

What stock Azure Service Operator (ASO) does when a spec field Azure treats as
immutable changes. Read on 2026-12-12 (BND-500): the source at the pin
(`b9dcbe48`, 16 commits after v2.22.0) and a run of the released v2.22.0 on
kind against the fake Resource Manager (`tests/immutable/run.sh`).

## What ASO itself enforces

ASO marks two things write-once, for every resource, in a validating webhook:
`spec.azureName` and `spec.owner`
(`v2/pkg/genruntime/admissions.go`, `ValidateWriteOnceProperties`, lines
36-81; the generator adds the call to every webhook,
`v2/tools/generator/internal/functions/kubernetes_admissions_validations.go`
lines 58 and 304). The check applies once the resource has been created
successfully. An `azureName` read from a ConfigMap is checked again in the
reconciler (`v2/internal/reconcilers/arm/azure_generic_arm_reconciler_instance.go`
line 567). A few hand-written webhooks add their own rules, for example
`VaultKey`'s key type, size and curve
(`v2/api/keyvault/v20230701/webhook/vault_key_webhook_types.go` lines 93-130).

ASO knows nothing else about immutability: no CRD rule (`self == oldSelf`
does not appear), no list in the generator, and the generator does not read
the ARM specs' `x-ms-mutability`. Every other change is sent to Azure as a
PUT, and Azure's answer decides.

## What ASO does with a refusal

`v2/internal/reconcilers/arm/errorclassification/error_classifier.go`, by the
error's code (lines 31-135):

| Code | Ready condition | Retried |
| --- | --- | --- |
| `PropertyChangeNotAllowed` and others listed as fatal (lines 90-104) | `False`, severity `Error` | No, until the spec changes |
| `BadRequest`, `InvalidParameter` and others (lines 75-88), and any unlisted HTTP 400 | `False`, severity `Warning` | Very slowly (over an hour in the run) |
| Anything else unlisted, such as a 409 | `False`, severity `Warning` | With backoff |

In every case the condition's reason is Azure's code and its message is
Azure's, a `CreateOrUpdateActionError` warning event is recorded, and ASO
never deletes and recreates the resource. Changing the field back is a new
generation, is sent again, and the object returns to `Ready=True`.

## What the run showed

| Change | Admission | Then | After changing it back |
| --- | --- | --- | --- |
| `StorageAccount` `location`, refused 409 `InvalidResourceLocation` | accepted | `Ready=False` `Warning`, 6 PUTs in 60s, stored value unchanged | `Ready=True` |
| `StorageAccount` `kind`, refused 409 `PropertyChangeNotAllowed` | accepted | `Ready=False` `Error`, 1 PUT | `Ready=True` |
| `StorageAccount` `kind`, refused 400 with an unlisted code | accepted | `Ready=False` `Warning`, 1 PUT, next try in about 70 minutes | `Ready=True` |
| `VirtualNetwork` `location`, refused 409 `InvalidResourceLocation` | accepted | `Ready=False` `Warning`, 6 PUTs in 60s | `Ready=True` |
| `StorageAccount` `kind`, `VirtualNetwork` `location`, no refusal | accepted | `Ready=True`, the new value stored | `Ready=True` |
| `StorageAccount` `azureName` | refused by webhook: `updating 'spec.azureName' is not allowed` | unchanged | nothing to do |
| `StorageAccount` `owner.name` | refused by webhook: `updating 'spec.owner.name' is not allowed` | unchanged | nothing to do |

## What the fake does not show

The fake Resource Manager does not check these properties for immutability. The refusals above are
chosen by the test (`fakearm --refuse`), so they show how ASO treats a given
status and code, **not** which code Azure sends for a given property, nor
whether Azure refuses or silently ignores it. Settling that needs a live run
(`docs/live-runs.md`): change each property on a real storage account and
virtual network and record the response.

## Deriving a replace-on list

`azureName` and `owner` apply to every kind. For other properties there is no
complete machine-readable source. The ARM specs carry
`x-ms-mutability: ["read", "create"]` on some properties: `location` on the
common-types `TrackedResource` (v1 to v6, so a storage account has it), but not
on the network specs' own `Resource.location` (so a virtual network does not),
and not on a storage account's `kind`. A list needs that annotation, resolved
through each resource's references, plus a reviewed list.
