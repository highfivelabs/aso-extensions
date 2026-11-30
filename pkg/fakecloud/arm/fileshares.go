// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/http"
	"regexp"
	"strings"
)

// Recovery Services backup of Azure file shares
// (Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers and
// their protectedItems, API 2026-07-01), as far as the fake models it, after
// the spec (specification/recoveryservicesbackup, stable/2026-07-01,
// bms.json and its AzureStorage examples) and Azure's REST guide for
// backing up Azure file shares:
//
//   - Discovery: POST .../backupFabrics/Azure/refreshContainers (with or
//     without a filter) makes the vault see the subscription's storage
//     accounts (protecteditems.go). Registering an account the vault has
//     not discovered is refused with 404.
//   - PUT of a protection container registers a storage account
//     (containerType StorageContainer): the account (sourceResourceId)
//     must exist and be discovered (404); the name must be the account's,
//     StorageContainer;Storage;<rg>;<account> (any case; 400); accessType
//     IdentityBased needs identityInfo (400); an account registered with
//     another vault is refused (400). A registered container may be PUT
//     again with operationType Reregister; without it, a PUT of a
//     registered container that changes it is refused (400). The answer is
//     202 with an Azure-AsyncOperation and a Location; the container is
//     stored at once, Registered and Healthy, with a protectedItemCount.
//   - DELETE of a container unregisters it (202), refused while it holds
//     protected items (400).
//   - POST .../protectionContainers/{c}/inquire (202, long-running) makes the
//     vault see the account's file shares as they are then. The vault's
//     backupProtectableItems lists, for each container inquired, the shares
//     of its account not yet protected, named azurefileshare;<hash of the
//     share's ID> (Azure's names are its own; the fake's are stable), with
//     friendlyName (the share), parentContainerFabricId (the account) and
//     protectableItemType AzureFileShare. backupProtectedItems lists the
//     vault's protected items. Both take a filter, which the fake reads
//     only for backupManagementType.
//   - PUT of a protected item in a storage container (protectedItemType
//     AzureFileShareProtectedItem): the container must be registered (404),
//     sourceResourceId must be its account (400), the item's name must be a
//     protectable (or already protected) share's of that account (404), the
//     policy must be a backup policy of the vault (400, 404) unless
//     protectionState is ProtectionStopped. It is long-running (202); the
//     item is stored with protectionState IRPending (until a first backup,
//     never taken), friendlyName the share, workloadType AzureFileShare,
//     backupManagementType AzureStorage.
//   - A share with a protected item cannot be deleted (Azure keeps a lock;
//     409), nor can a storage account with a registered container whose
//     acquireStorageAccountLock is Acquire (409, Azure's delete lock).
//
// Not modelled: backups and restores, soft delete (Azure keeps a deleted
// item's data for the retention days, and a container cannot be
// unregistered until it is gone), the policy's workload type (an
// AzureStorage policy), the vault's identity and its rights on the
// account (IdentityBased access), and Azure's exact error codes.
var (
	backupContainer      = regexp.MustCompile(`(?i)^(/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.recoveryservices/vaults/[^/]+)/backupfabrics/([^/]+)/protectioncontainers/([^/]+)$`)
	backupInquire        = regexp.MustCompile(`(?i)^(/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.recoveryservices/vaults/[^/]+/backupfabrics/[^/]+/protectioncontainers/[^/]+)/inquire$`)
	vaultItemLists       = regexp.MustCompile(`(?i)^(/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.recoveryservices/vaults/[^/]+)/(backupprotectableitems|backupprotecteditems)$`)
	backupStorageAccount = regexp.MustCompile(`(?i)^/subscriptions/([^/]+)/resourcegroups/([^/]+)/providers/microsoft\.storage/storageaccounts/([^/]+)$`)
	storageShare         = regexp.MustCompile(`(?i)^(/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.storage/storageaccounts/[^/]+)/fileservices/default/shares/([^/]+)$`)
)

const fileShareItemType = "AzureFileShareProtectedItem"

// FileShareItemName is the fake's name for a share's protectable item.
func FileShareItemName(shareID string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(strings.ToLower(shareID)))
	return fmt.Sprintf("azurefileshare;%016x", h.Sum64())
}

// serveFileShareBackup answers what the fake models of file share backup;
// it reports whether path was one of those requests.
func (a *ARM) serveFileShareBackup(w http.ResponseWriter, r *http.Request, path string) bool {
	switch {
	case backupContainer.MatchString(path) && r.Method == http.MethodPut:
		a.putStorageContainer(w, r, path, backupContainer.FindStringSubmatch(path))
	case backupContainer.MatchString(path) && r.Method == http.MethodDelete:
		a.deleteStorageContainer(w, r, path)
	case backupInquire.MatchString(path) && r.Method == http.MethodPost:
		a.inquire(w, r, backupInquire.FindStringSubmatch(path)[1])
	case vaultItemLists.MatchString(path) && r.Method == http.MethodGet:
		m := vaultItemLists.FindStringSubmatch(path)
		a.listVaultItems(w, r, m[1], strings.ToLower(m[2]))
	case backupItem.MatchString(path) && r.Method == http.MethodPut && strings.HasPrefix(strings.ToLower(backupItem.FindStringSubmatch(path)[3]), "storagecontainer;"):
		a.putFileShareItem(w, r, path, backupItem.FindStringSubmatch(path))
	case (storageShare.MatchString(path) || backupStorageAccount.MatchString(path)) && r.Method == http.MethodDelete:
		if msg := a.backupHolds(path); msg != "" {
			writeError(w, http.StatusConflict, "ScopeLocked", msg)
			return true
		}
		return false
	default:
		return false
	}
	return true
}

func (a *ARM) accepted(w http.ResponseWriter, r *http.Request, base string) {
	op := a.newBackupOperation()
	q := "?api-version=" + r.URL.Query().Get("api-version")
	w.Header().Set("Azure-AsyncOperation", baseURL(r)+base+"/operationsStatus/"+op+q)
	w.Header().Set("Location", baseURL(r)+base+"/operationResults/"+op+q)
	w.Header().Set("Retry-After", "1")
	w.WriteHeader(http.StatusAccepted)
}

func (a *ARM) putStorageContainer(w http.ResponseWriter, r *http.Request, id string, m []string) {
	vault, fabricName, name := m[1], m[2], m[3]
	if !a.exists(vault) {
		writeError(w, http.StatusNotFound, "ParentResourceNotFound", "The vault "+vault+" was not found.")
		return
	}
	if !strings.EqualFold(fabricName, "Azure") {
		writeError(w, http.StatusBadRequest, "BMSUserErrorInvalidInput", "The fabric "+fabricName+" is not Azure.")
		return
	}
	body := map[string]any{}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "InvalidRequestContent", err.Error())
		return
	}
	props, _ := body["properties"].(map[string]any)
	str := func(k string) string { s, _ := props[k].(string); return s }
	if !strings.EqualFold(str("containerType"), "StorageContainer") {
		writeError(w, http.StatusBadRequest, "BMSUserErrorInvalidInput", "The fake registers storage accounts only (containerType StorageContainer), not "+str("containerType")+".")
		return
	}
	source := str("sourceResourceId")
	sa := backupStorageAccount.FindStringSubmatch(source)
	if sa == nil {
		writeError(w, http.StatusBadRequest, "BMSUserErrorInvalidInput", "sourceResourceId "+source+" is not a storage account.")
		return
	}
	if !a.exists(source) {
		writeError(w, http.StatusNotFound, "ResourceNotFound", "The storage account "+source+" was not found.")
		return
	}
	if !a.discovered[strings.ToLower(vault)][strings.ToLower(source)] {
		writeError(w, http.StatusNotFound, "BMSUserErrorContainerObjectNotFound", "The vault has not discovered the storage account "+source+"; refresh its containers (POST backupFabrics/Azure/refreshContainers) first.")
		return
	}
	if !strings.EqualFold(name, "StorageContainer;Storage;"+sa[2]+";"+sa[3]) {
		writeError(w, http.StatusBadRequest, "BMSUserErrorInvalidInput", "The container of "+source+" is StorageContainer;Storage;"+sa[2]+";"+sa[3]+", not "+name+".")
		return
	}
	if strings.EqualFold(str("accessType"), "IdentityBased") && props["identityInfo"] == nil {
		writeError(w, http.StatusBadRequest, "BMSUserErrorInvalidInput", "accessType IdentityBased needs identityInfo.")
		return
	}
	for k, res := range a.resources {
		if cm := backupContainer.FindStringSubmatch(k); cm != nil && !strings.EqualFold(cm[1], vault) {
			p, _ := (*res)["properties"].(map[string]any)
			if s, _ := p["sourceResourceId"].(string); strings.EqualFold(s, source) {
				writeError(w, http.StatusBadRequest, "BMSUserErrorStorageAccountRegisteredToAnotherVault", "The storage account "+source+" is registered with the vault "+cm[1]+".")
				return
			}
		}
	}
	key := strings.ToLower(id)
	count := float64(0)
	if old, ok := a.resources[key]; ok {
		p, _ := (*old)["properties"].(map[string]any)
		count, _ = p["protectedItemCount"].(float64)
		if !strings.EqualFold(str("operationType"), "Reregister") {
			for _, k := range []string{"acquireStorageAccountLock", "accessType"} {
				if was, _ := p[k].(string); was != "" && str(k) != "" && !strings.EqualFold(was, str(k)) {
					writeError(w, http.StatusBadRequest, "BMSUserErrorContainerAlreadyRegistered", "The storage account is registered; change "+k+" with operationType Reregister.")
					return
				}
			}
		}
	}
	delete(props, "operationType")
	if props["acquireStorageAccountLock"] == nil {
		props["acquireStorageAccountLock"] = "Acquire"
	}
	if props["accessType"] == nil {
		props["accessType"] = "KeyBased"
	}
	props["backupManagementType"] = "AzureStorage"
	props["friendlyName"] = sa[3]
	props["registrationStatus"] = "Registered"
	props["healthStatus"] = "Healthy"
	props["protectedItemCount"] = count
	props["resourceGroup"] = sa[2]
	c := resource{"id": id, "name": name, "type": typeOf(id), "properties": props}
	a.setSystemData(key, c)
	a.resources[key] = &c
	a.accepted(w, r, id)
}

func (a *ARM) deleteStorageContainer(w http.ResponseWriter, r *http.Request, id string) {
	key := strings.ToLower(id)
	if _, ok := a.resources[key]; !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	for k := range a.resources {
		if strings.HasPrefix(k, key+"/protecteditems/") {
			writeError(w, http.StatusBadRequest, "BMSUserErrorContainerHasDatasources", "The container "+id+" holds protected items; stop protection and delete them first.")
			return
		}
	}
	delete(a.resources, key)
	delete(a.inquired, key)
	a.accepted(w, r, id)
}

func (a *ARM) inquire(w http.ResponseWriter, r *http.Request, container string) {
	key := strings.ToLower(container)
	res, ok := a.resources[key]
	if !ok {
		writeError(w, http.StatusNotFound, "BMSUserErrorContainerObjectNotFound", "The container "+container+" is not registered.")
		return
	}
	if a.inquired == nil {
		a.inquired = map[string]bool{}
	}
	p, _ := (*res)["properties"].(map[string]any)
	source, _ := p["sourceResourceId"].(string)
	// The shares the inquiry sees are those there now: remember each.
	for k := range a.resources {
		if sm := storageShare.FindStringSubmatch(k); sm != nil && strings.EqualFold(sm[1], source) {
			a.inquired[k] = true
		}
	}
	a.inquired[key] = true
	a.accepted(w, r, container)
}

// protectableShares are the shares the vault's inquired containers saw
// and does not protect yet, as protectable items.
func (a *ARM) protectableShares(vault string) []map[string]any {
	prefix := strings.ToLower(vault) + "/backupfabrics/azure/protectioncontainers/"
	protected := map[string]bool{}
	for k := range a.resources {
		if strings.HasPrefix(k, prefix) && backupItem.MatchString(k) {
			protected[strings.ToLower(backupItem.FindStringSubmatch(k)[4])] = true
		}
	}
	var out []map[string]any
	for k, res := range a.resources {
		if !strings.HasPrefix(k, prefix) || !backupContainer.MatchString(k) || !a.inquired[k] {
			continue
		}
		p, _ := (*res)["properties"].(map[string]any)
		source, _ := p["sourceResourceId"].(string)
		sa := backupStorageAccount.FindStringSubmatch(source)
		for sk, share := range a.resources {
			sm := storageShare.FindStringSubmatch(sk)
			if sm == nil || !strings.EqualFold(sm[1], source) || !a.inquired[sk] {
				continue
			}
			shareID, _ := (*share)["id"].(string)
			name := FileShareItemName(shareID)
			if protected[strings.ToLower(name)] {
				continue
			}
			out = append(out, map[string]any{
				"id":   vault + "/backupFabrics/Azure/protectionContainers/" + lastSegment(k) + "/protectableItems/" + name,
				"name": name,
				"type": "Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers/protectableItems",
				"properties": map[string]any{
					"protectableItemType":         "AzureFileShare",
					"backupManagementType":        "AzureStorage",
					"workloadType":                "AzureFileShare",
					"friendlyName":                lastSegment(shareID),
					"parentContainerFabricId":     source,
					"parentContainerFriendlyName": sa[3],
					"protectionState":             "NotProtected",
				},
			})
		}
	}
	return out
}

func (a *ARM) listVaultItems(w http.ResponseWriter, r *http.Request, vault, collection string) {
	if !a.exists(vault) {
		writeError(w, http.StatusNotFound, "ResourceNotFound", "The vault "+vault+" was not found.")
		return
	}
	filter := strings.ToLower(r.URL.Query().Get("$filter"))
	wanted := ""
	if i := strings.Index(filter, "backupmanagementtype eq '"); i >= 0 {
		rest := filter[i+len("backupmanagementtype eq '"):]
		if j := strings.Index(rest, "'"); j >= 0 {
			wanted = rest[:j]
		}
	}
	items := []map[string]any{}
	if collection == "backupprotectableitems" {
		if wanted == "" || wanted == "azurestorage" {
			items = append(items, a.protectableShares(vault)...)
		}
	} else {
		prefix := strings.ToLower(vault) + "/backupfabrics/"
		for k, res := range a.resources {
			if !strings.HasPrefix(k, prefix) || !backupItem.MatchString(k) {
				continue
			}
			p, _ := (*res)["properties"].(map[string]any)
			if bm, _ := p["backupManagementType"].(string); wanted != "" && strings.ToLower(bm) != wanted {
				continue
			}
			items = append(items, map[string]any(*res))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"value": items})
}

func (a *ARM) putFileShareItem(w http.ResponseWriter, r *http.Request, id string, m []string) {
	vault, container, name := m[1], m[3], m[4]
	containerID := vault + "/backupFabrics/Azure/protectionContainers/" + container
	c, ok := a.resources[strings.ToLower(containerID)]
	if !ok {
		writeError(w, http.StatusNotFound, "BMSUserErrorContainerObjectNotFound", "The storage container "+containerID+" is not registered; register the storage account first.")
		return
	}
	cp, _ := (*c)["properties"].(map[string]any)
	account, _ := cp["sourceResourceId"].(string)
	body := map[string]any{}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "InvalidRequestContent", err.Error())
		return
	}
	props, _ := body["properties"].(map[string]any)
	if props == nil {
		writeError(w, http.StatusBadRequest, "BMSUserErrorInvalidInput", "A protected item needs properties.")
		return
	}
	if t, _ := props["protectedItemType"].(string); !strings.EqualFold(t, fileShareItemType) {
		writeError(w, http.StatusBadRequest, "BMSUserErrorInvalidInput", "A storage container holds file shares (protectedItemType "+fileShareItemType+"), not "+t+".")
		return
	}
	if source, _ := props["sourceResourceId"].(string); !strings.EqualFold(source, account) {
		writeError(w, http.StatusBadRequest, "BMSUserErrorInvalidInput", "sourceResourceId "+source+" is not the container's storage account "+account+".")
		return
	}
	shareID := ""
	for k, res := range a.resources {
		if sm := storageShare.FindStringSubmatch(k); sm != nil && strings.EqualFold(sm[1], account) {
			if sid, _ := (*res)["id"].(string); strings.EqualFold(FileShareItemName(sid), name) {
				shareID = sid
			}
		}
	}
	key := strings.ToLower(id)
	_, known := a.resources[key]
	if shareID == "" || (!known && !a.inquired[strings.ToLower(shareID)]) {
		writeError(w, http.StatusNotFound, "BMSUserErrorProtectableItemNotFound", "The vault knows no protectable file share "+name+" in "+account+"; inquire the container first.")
		return
	}
	state, _ := props["protectionState"].(string)
	switch state {
	case "", "Protected", "BackupsSuspended", "ProtectionStopped":
	default:
		writeError(w, http.StatusBadRequest, "BMSUserErrorInvalidInput", "protectionState "+state+" cannot be set; use Protected, BackupsSuspended or ProtectionStopped.")
		return
	}
	policy, _ := props["policyId"].(string)
	if policy == "" && state != "ProtectionStopped" {
		writeError(w, http.StatusBadRequest, "BMSUserErrorPolicyNotFound", "policyId is required to protect a file share.")
		return
	}
	if policy != "" {
		pm := backupPolicyOfVault.FindStringSubmatch(policy)
		if pm == nil || !strings.EqualFold(pm[1], vault) {
			writeError(w, http.StatusBadRequest, "BMSUserErrorInvalidPolicyInput", "policyId "+policy+" is not a backup policy of the vault "+vault+".")
			return
		}
		if !a.exists(policy) {
			writeError(w, http.StatusNotFound, "BMSUserErrorPolicyNotFound", "The backup policy "+policy+" was not found.")
			return
		}
	}
	if state == "" || state == "Protected" {
		state = "IRPending"
	}
	props["protectionState"] = state
	props["sourceResourceId"] = account
	props["containerName"] = strings.ToLower(container)
	props["friendlyName"] = lastSegment(shareID)
	props["backupManagementType"] = "AzureStorage"
	props["workloadType"] = "AzureFileShare"
	props["protectionStatus"] = "Healthy"
	item := resource{"id": id, "name": name, "type": typeOf(id), "properties": props}
	a.setSystemData(key, item)
	a.resources[key] = &item
	if !known {
		n, _ := cp["protectedItemCount"].(float64)
		cp["protectedItemCount"] = n + 1
	}
	a.accepted(w, r, id)
}

// backupHolds says why a share or storage account cannot be deleted while
// a vault backs it up, or "".
func (a *ARM) backupHolds(id string) string {
	for k, res := range a.resources {
		p, _ := (*res)["properties"].(map[string]any)
		source, _ := p["sourceResourceId"].(string)
		switch {
		case backupItem.MatchString(k) && storageShare.MatchString(id):
			friendly, _ := p["friendlyName"].(string)
			sm := storageShare.FindStringSubmatch(id)
			if strings.EqualFold(source, sm[1]) && strings.EqualFold(friendly, sm[2]) {
				return "The file share " + id + " is backed up by " + k + "; stop its protection first."
			}
		case backupContainer.MatchString(k) && backupStorageAccount.MatchString(id):
			if lock, _ := p["acquireStorageAccountLock"].(string); strings.EqualFold(source, id) && strings.EqualFold(lock, "Acquire") {
				return "The storage account " + id + " is locked by its registration with a Recovery Services vault (acquireStorageAccountLock Acquire); unregister it first."
			}
		}
	}
	return ""
}
