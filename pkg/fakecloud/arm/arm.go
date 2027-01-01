// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package arm is a fake Azure Resource Manager, for tests and test builds
// only: a store of resources by ARM ID (PUT, GET, DELETE of any resource
// whose parent exists, the body kept as sent with id, name, type and a
// provisioningState of Succeeded added; no properties are checked), and
// management locks
// (Microsoft.Authorization/locks, API 2020-05-01) at any scope that
// exists. Locks behave as Azure documents them
// (https://learn.microsoft.com/azure/azure-resource-manager/management/lock-resources):
// a lock applies to its scope and everything under it; CanNotDelete
// refuses a DELETE, ReadOnly refuses a PUT and a DELETE, each with 409
// ScopeLocked; deleting a scope that holds a locked resource is refused
// too. Locks themselves can always be changed and removed.
//
// Tenant scope: the tenant root ("/") always exists, so a resource whose ID
// starts at /providers (a management group, a subscription alias) can be
// created. Management groups (Microsoft.Management/managementGroups) form a
// hierarchy: a group's properties.details.parent.id must name a group that
// exists, a group cannot become its own descendant's child, and a group that
// has child groups or subscriptions cannot be deleted. The tenant root group
// (/providers/Microsoft.Management/managementGroups/<tenant ID>, the Tenant
// field) always exists, as in Azure: it can be a parent, hold settings
// (…/settings/default) and be updated, and cannot be deleted. A subscription is in
// one group at a time: putting it in a group (…/managementGroups/g/subscriptions/s)
// takes it out of the group it was in. The error codes for those refusals are
// this fake's, not Azure's.
//
// Azure Policy definitions, set definitions, assignments and exemptions are
// checked for where they are kept and what they name (policy.go); so are
// policy remediations and attestations (policyinsights.go), and role
// definitions and Privileged Identity Management requests (pim.go: built-in
// roles listed by name, schedule requests that cannot be deleted), access
// reviews and the tenant's subscription policy (accessreview.go: flat PUT
// bodies kept as properties, GUID names, singletons that cannot be
// deleted), Network Watcher connection monitors and address prefix sets
// (networkwatcher.go: test groups that name the monitor's own endpoints and
// test configurations, CIDR prefixes), Defender for Cloud governance rules
// (governance.go: GUID keys, one priority per scope), template deployments
// (deployments.go: each PUT a counted run, a record kept apart from what the
// run made), Sentinel settings and
// the workspace manager (sentinel.go: settings named by kind, members,
// groups and assignments that name what exists), Defender custom
// assessments (assessments.go: GUID metadata keys, an assessment named after
// metadata that exists), Cosmos DB role definitions and assignments for the
// Cassandra, Gremlin, MongoDB and Table APIs (cosmosrbac.go: GUID names, an
// assignment's definition of the same API and account), Azure Compute
// Gallery and dedicated host groups (gallery.go: names, versions and their
// sources, fault domains), Static Web Apps' children and an app's virtual
// network connections (staticsites.go: what they link to exists), an app's
// or slot's sidecar containers and private access (sitechildren.go: one main
// container, the networks named exist), App Service Environments
// (hostingenvironments.go: the network named exists, a custom DNS suffix
// with its certificate), SQL Managed Instance children and instance pools
// (sqlmanagedinstance.go: keys and the protector naming one, assessments'
// storage, Entra-only authentication after an Entra admin), SQL DevOps
// auditing and workload groups (sqlserverextras.go: a target, shares within
// their cap), Microsoft Foundry managed networks and outbound rules
// (foundry.go: the default name, no way back to V1, a rule's target
// exists), Azure Cosmos DB for PostgreSQL clusters (cosmospostgres.go: what
// a new cluster needs, its node count, a replica's source, firewall rule
// addresses, role passwords), Cosmos DB fleets and MongoDB vCore cluster
// users (cosmosfleet.go: a fleetspace's pool, the account a fleetspace
// account names, a user's Entra object ID), storage connectors, data shares
// and blob access points (storagenewcomers.go: source types kept, what a
// new share needs), Container Apps sandbox groups and SRE agents
// (appextras.go: a group's environment link kept, what they name exists, a
// subnet with AzureVNet egress), Recovery Services vault settings
// (vaultsettings.go: soft delete always on, redundancy locked by protected
// items, customer-managed keys kept), DevTest Labs (devtestlab.go: fixed
// schedule and cost names, a lab VM's network and subnet in its lab, its
// sign-in, a secret's value), Azure Site Recovery (siterecovery.go: one
// Azure fabric per region, a policy's snapshot frequency, what mappings,
// replicated items and recovery plans name, a mapping for each item), App
// Service leftovers (webextras.go: a certificate's source, the gateway's
// name, a static web app's basic authentication, a slot's repository, a
// Kubernetes environment's custom location), Logic Apps API connections,
// custom APIs and data gateways (logicconnections.go: the API a connection
// uses in its region, its parameter values kept aside, a custom API's
// definition, a gateway's installation), Application Insights smart
// detection rules (smartdetection.go: a rule Azure defines, no DELETE),
// alert processing rules (alertprocessing.go: global, scopes and action
// groups that exist, one action, a schedule in order), virtual network TAP
// (vnettap.go: one destination that exists, a VXLAN port, a tap
// configuration naming a TAP that exists, the TAP listing its
// configurations), Service Bus and Event Hubs namespaces' network rule
// sets and disaster recovery aliases and Event Hubs application groups
// (messaging.go: the default rule set, IPv4 masks, subnets that exist, a
// partner namespace of the same service in one pairing, a client group
// identifier, unique policy names), Event Grid system topics, event
// subscriptions and MQTT broker children (eventgrid.go: one system topic a
// source, destinations that exist, https webhooks, topic templates,
// permission bindings naming what exists), API Management operations,
// policies, tags, schemas and providers (apimanagement.go: required
// properties, declared template parameters, <policies> XML, tags that exist,
// identity provider types), a MySQL flexible server's threat protection
// setting (mysql.go: Default, Enabled or Disabled, no DELETE), container
// group profiles and NGroups (containerinstance.go: containers with images
// and requests, profiles that exist), Web PubSub and SignalR children
// (signalr.go: SKUs, Premium replicas elsewhere, hub names, certificates and
// domains, shared private links to what exists), Azure Data Explorer
// cluster children (kusto.go: leader clusters, private link targets, images,
// one script source), Azure Monitor
// pipeline groups
// (monitorpipeline.go: a custom location, unique and complete receivers,
// processors and exporters, pipelines naming what is declared), a VM's
// diagnostic run commands (diagnosticruncommands.go: one source, a gallery
// script that exists), budgets
// and cost exports (cost.go: Cost Management scopes, notifications, delivery,
// an obfuscated SAS token), and site-to-site VPN connections and local
// network gateways (vpn.go: the gateways a connection names, a shared key
// kept but not returned), and ExpressRoute circuits, peerings,
// authorizations, Global Reach connections, ports, and gateways in a
// Virtual WAN hub with their connections (expressroute.go: keys Azure makes,
// children a parent's PUT keeps or deletes, authorization keys redeemed
// across subscriptions, one gateway per hub), and managed HSMs, their keys
// and Key Vault private endpoint connections (keyvault.go: what an HSM is
// created with, keys a PUT does not change and Resource Manager does not
// delete, connections a private endpoint makes).
//
// Log Analytics clusters, data sources and storage insight configs are
// checked too (loganalytics.go: commitment tiers, a storage key kept aside).
//
// Operations Management solutions are checked too (operationsmanagement.go:
// the workspace a solution is enabled on, a gallery solution's name and plan).
//
// AKS and fleet managed namespaces and node pool snapshots are checked too
// (containerservice.go: namespace names, the agent pool a snapshot is of).
//
// Container registry tasks and connected registries are checked too
// (containerregistry.go: a task's step and platform, tokens and credentials
// kept but not returned, a connected registry's mode and tokens).
//
// Source control configurations and Kubernetes configuration private link
// scopes are checked too (kubernetesconfiguration.go: the cluster, protected
// settings kept but not returned).
//
// An App Service app's app settings and connection strings are served as
// Azure serves them: PUT and POST .../list only (web.go).
//
// Activity log profiles and workbook templates are checked too (insights.go:
// one log profile per subscription, its destination, a template's galleries).
//
// Properties Azure computes (an address, a principal ID, a login server, a
// vault's URI) are filled in, and children Azure makes with their parent (a
// storage account's default services, a DNS zone's SOA record set) are made
// (computed.go); Key Vault keys are served in the vault's data plane too
// (vaultkeys.go).
//
// It accepts a request only when Authorize accepts its bearer token, so a
// test decides which identity may use it.
package arm

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const locksType = "Microsoft.Authorization/locks"

// LockProperties are a lock's properties.
type LockProperties struct {
	Level  string      `json:"level"`
	Notes  string      `json:"notes,omitempty"`
	Owners []LockOwner `json:"owners,omitempty"`
}

// LockOwner is a lock owner, kept as sent; it changes nothing.
type LockOwner struct {
	ApplicationID string `json:"applicationId,omitempty"`
}

type lock struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Type       string         `json:"type"`
	Properties LockProperties `json:"properties"`
	scope      string
}

// resource is a resource as sent (location, tags, properties, whatever else)
// with id, name and type added.
type resource map[string]any

// ARM is the fake. Use New.
type ARM struct {
	// Authorize decides whether a bearer token may use Resource Manager.
	Authorize func(token string) bool

	mu        sync.Mutex
	resources map[string]*resource // by lower-case ID
	locks     map[string]*lock     // by lower-case lock ID
	// sharedKeys holds connections' shared keys, which are not returned
	// (vpn.go), by lower-case connection ID.
	sharedKeys map[string]string
	// unlocked holds the resource guard proxies an unlockDelete has opened
	// for their next DELETE (backup.go).
	unlocked map[string]bool
	// backupOps are the backup operations in progress, by operation ID,
	// with the polls left before each is done; opSeq numbers them; and
	// discovered holds, by lower-case vault ID, the virtual machines a
	// vault's last container refresh saw (protecteditems.go).
	backupOps  map[string]int
	opSeq      int
	discovered map[string]map[string]bool
	// inquired holds, by lower-case container ID, the storage containers
	// asked for their file shares (inquire; fileshares.go).
	inquired map[string]bool
	// analyticsItems holds Application Insights Analytics items, by
	// component, scope path and (for a user's own) bearer token, then by
	// Id (analyticsitems.go).
	analyticsItems map[string]map[string]map[string]any
	// Log records every request: "METHOD path status".
	Log []string
	// Now is the clock systemData's times come from (time.Now when nil).
	Now func() time.Time
	// Tenant is the tenant ID written into identities and Key Vault's
	// challenge (DefaultTenant when empty; computed.go).
	Tenant string
	// VaultSuffix is the DNS suffix of vaults' data planes (vault.azure.net
	// when empty): a request whose Host is under it is a data-plane request
	// to that vault (vaultkeys.go).
	VaultSuffix string
	// AuthorizeVault decides whether a bearer token may use a vault's data
	// plane; nil refuses every token.
	AuthorizeVault func(token string) bool
	// rotationPolicies holds keys' rotation policies (vaultkeys.go), by
	// lower-case key ID.
	rotationPolicies map[string]map[string]any
	// deploymentRuns counts each template deployment's runs, by lower-case
	// deployment ID (deployments.go).
	deploymentRuns map[string]int
	// For tests, by lower-case ID (tagsapi.go): leftOut names what a GET of a
	// resource leaves out of its properties, failing holds the resources whose
	// next PUT Azure accepts and then fails, and unanswered those whose next
	// PUT ends without an answer, true when Azure did as it says.
	leftOut    map[string][]string
	failing    map[string]bool
	unanswered map[string]bool
}

// New returns an empty fake Resource Manager.
func New(authorize func(token string) bool) *ARM {
	return &ARM{Authorize: authorize, resources: map[string]*resource{}, locks: map[string]*lock{}, sharedKeys: map[string]string{}, unlocked: map[string]bool{}}
}

// AddResource puts a resource (a resource group, or any resource) in the
// store, as if it had been created, for tests.
func (a *ARM) AddResource(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.resources[strings.ToLower(id)] = &resource{"id": id, "name": lastSegment(id), "type": typeOf(id)}
}

// RemoveResource takes a resource out of the store, for tests (one that Azure
// let expire, or somebody deleted there).
func (a *ARM) RemoveResource(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.resources, strings.ToLower(id))
}

// SetProvisioningState sets a stored resource's provisioningState, for tests
// (a resource Azure is still making, or failed to make).
func (a *ARM) SetProvisioningState(id, state string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.resources[strings.ToLower(id)]
	if !ok {
		return
	}
	properties, _ := (*r)["properties"].(map[string]any)
	if properties == nil {
		properties = map[string]any{}
		(*r)["properties"] = properties
	}
	properties["provisioningState"] = state
}

// Requests is Log as it is now, safe to read while requests are served.
func (a *ARM) Requests() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.Log[:len(a.Log):len(a.Log)]
}

// Edit changes a stored resource in place, for tests (a change somebody made
// in the portal). It is false when there is no such resource.
func (a *ARM) Edit(id string, change func(map[string]any)) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.resources[strings.ToLower(id)]
	if ok {
		change(*r)
	}
	return ok
}

// Resource returns the stored resource with the given ARM ID, as JSON, for
// tests. A lock, kept apart from the other resources, is returned as Azure
// shows it (id, name, type, properties).
func (a *ARM) Resource(id string) (map[string]any, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r, ok := a.resources[strings.ToLower(id)]; ok {
		return *r, true
	}
	l, ok := a.locks[strings.ToLower(id)]
	if !ok {
		return nil, false
	}
	b, err := json.Marshal(l)
	if err != nil {
		return nil, false
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, false
	}
	return m, true
}

// HasResource is whether the store holds the resource (a lock among them),
// for tests.
func (a *ARM) HasResource(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.resources[strings.ToLower(id)]; ok {
		return true
	}
	_, ok := a.locks[strings.ToLower(id)]
	return ok
}

// Lock returns the lock with the given ARM ID, for tests.
func (a *ARM) Lock(id string) (LockProperties, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	l, ok := a.locks[strings.ToLower(id)]
	if !ok {
		return LockProperties{}, false
	}
	return l.Properties, true
}

// Locks lists the IDs of every lock, sorted, for tests.
func (a *ARM) Locks() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	ids := make([]string, 0, len(a.locks))
	for _, l := range a.locks {
		ids = append(ids, l.ID)
	}
	sort.Strings(ids)
	return ids
}

var (
	subscriptionScope  = regexp.MustCompile(`(?i)^/subscriptions/[^/]+$`)
	resourceGroupScope = regexp.MustCompile(`(?i)^/subscriptions/[^/]+/resourcegroups/[^/]+$`)
	lockPath           = regexp.MustCompile(`(?i)^(.*)/providers/microsoft\.authorization/locks/([^/]+)$`)
	managementGroup    = regexp.MustCompile(`(?i)^/providers/microsoft\.management/managementgroups/[^/]+$`)
	mgSubscription     = regexp.MustCompile(`(?i)^(/providers/microsoft\.management/managementgroups/[^/]+)/subscriptions/([^/]+)$`)
)

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// ServeHTTP implements Resource Manager.
func (a *ARM) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rec := &recorder{ResponseWriter: w, status: http.StatusOK}
	defer func() { a.Log = append(a.Log, r.Method+" "+r.URL.Path+" "+http.StatusText(rec.status)) }()

	if vault := a.vaultOf(r); vault != "" {
		a.serveVault(rec, r, vault)
		return
	}
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") || a.Authorize == nil || !a.Authorize(strings.TrimPrefix(auth, "Bearer ")) {
		writeError(rec, http.StatusUnauthorized, "InvalidAuthenticationToken", "fake resource manager: this identity may not use Resource Manager")
		return
	}
	if r.URL.Query().Get("api-version") == "" {
		writeError(rec, http.StatusBadRequest, "MissingApiVersionParameter", "The api-version query parameter (?api-version=) is required for all requests.")
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	a.ensureTenantRootGroup()
	if m := lockPath.FindStringSubmatch(path); m != nil {
		a.serveLock(rec, r, m[1], m[2])
		return
	}
	if a.serveGroupResources(rec, r, path) {
		return
	}
	if a.serveRoleDefinitions(rec, r, path) {
		return
	}
	if a.serveAgentRegistration(rec, r, path) {
		return
	}
	if a.serveRequired(rec, r, path) {
		return
	}
	if a.serveUnlockDelete(rec, r, path) {
		return
	}
	if a.serveTags(rec, r, path) {
		return
	}
	if a.serveListed(rec, r, path) {
		return
	}
	if a.serveWebConfig(rec, r, path) {
		return
	}
	if a.serveBackup(rec, r, path) {
		return
	}
	if a.serveNetworkMapping(rec, r, path) {
		return
	}
	if a.serveAnalyticsItems(rec, r, path) {
		return
	}
	if a.serveImmutabilityPolicy(rec, r, path) {
		return
	}
	a.serveResource(rec, r, path)
}

func (a *ARM) serveLock(w http.ResponseWriter, r *http.Request, scope, name string) {
	id := scope + "/providers/" + locksType + "/" + name
	key := strings.ToLower(id)
	switch r.Method {
	case http.MethodGet:
		l, ok := a.locks[key]
		if !ok {
			writeError(w, http.StatusNotFound, "LockNotFound", "The lock "+name+" could not be found.")
			return
		}
		writeJSON(w, http.StatusOK, l)
	case http.MethodPut:
		if !a.exists(scope) {
			writeError(w, http.StatusNotFound, "ResourceNotFound", "The resource "+scope+" was not found.")
			return
		}
		var body struct {
			Properties LockProperties `json:"properties"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidRequestContent", err.Error())
			return
		}
		if body.Properties.Level != "CanNotDelete" && body.Properties.Level != "ReadOnly" {
			writeError(w, http.StatusBadRequest, "LockLevelInvalid", "The lock level must be CanNotDelete or ReadOnly.")
			return
		}
		status := http.StatusOK
		if _, ok := a.locks[key]; !ok {
			status = http.StatusCreated
		}
		l := &lock{ID: id, Name: name, Type: locksType, Properties: body.Properties, scope: scope}
		a.locks[key] = l
		writeJSON(w, status, l)
	case http.MethodDelete:
		if _, ok := a.locks[key]; !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		delete(a.locks, key)
		w.WriteHeader(http.StatusOK)
	default:
		writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", r.Method)
	}
}

func (a *ARM) serveResource(w http.ResponseWriter, r *http.Request, id string) {
	key := strings.ToLower(id)
	a.addMarketplaceTerms(id)
	switch r.Method {
	case http.MethodGet:
		res, ok := a.resources[key]
		if !ok {
			writeError(w, http.StatusNotFound, "ResourceNotFound", "The resource "+id+" was not found.")
			return
		}
		writeJSON(w, http.StatusOK, a.shown(id, a.render(id, *res)))
	case http.MethodHead:
		// CheckExistence, which ASO's reconciler uses for a resource with
		// no GET (an API Management workspace group's users): 204 or 404.
		if _, ok := a.resources[key]; ok {
			w.WriteHeader(http.StatusNoContent)
		} else {
			w.WriteHeader(http.StatusNotFound)
		}
	case http.MethodPut:
		if taken, ok := a.unanswered[key]; ok {
			delete(a.unanswered, key)
			if taken {
				a.serveResource(&recorder{ResponseWriter: noAnswer{http.Header{}}}, r, id)
			}
			writeError(w, http.StatusGatewayTimeout, "GatewayTimeout", "The gateway did not receive a response in time.")
			return
		}
		if l := a.lockOver(id, "ReadOnly"); l != nil {
			writeScopeLocked(w, r.Method, id, l)
			return
		}
		parent := parentOf(id)
		if parent != "" && !a.exists(parent) {
			code := "ParentResourceNotFound"
			if resourceGroupScope.MatchString(parent) {
				code = "ResourceGroupNotFound"
			}
			writeError(w, http.StatusNotFound, code, "The parent resource "+parent+" of "+id+" was not found.")
			return
		}
		body := map[string]any{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidRequestContent", err.Error())
			return
		}
		body["id"], body["name"], body["type"] = id, lastSegment(id), typeOf(id)
		if managementGroup.MatchString(id) {
			if code, msg := a.checkGroupParent(id, body); code != "" {
				writeError(w, http.StatusBadRequest, code, msg)
				return
			}
		}
		a.makeAVSKeys(id, body)
		a.makePeeringKeys(id, body)
		if status, code, msg := a.checkPolicy(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := checkFlatBody(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := checkMarketplaceTerms(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkCost(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		status, code, msg, after := a.checkPIM(id, body)
		if code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkMaintenance(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := checkChaos(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkLogAnalytics(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkOperationsManagement(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkContainerService(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkContainerRegistry(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkKubernetesConfiguration(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkDNS(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkFilters(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkInsights(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkVPN(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkVirtualWAN(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkVPNGateway(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkNetworkManager(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkNetworkWatcher(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkPacketCapture(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkNetworkProfile(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkNetApp(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkDeployment(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkGovernance(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkSentinel(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkAssessments(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkCosmosRBAC(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkGallery(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkStaticSites(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkPrivateEndpointConnections(id); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkSQLJobs(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkSiteChildren(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkHostingEnvironments(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkSQLManagedInstance(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkSQLServerExtras(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkFoundry(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkCosmosPostgres(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkCosmosFleet(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkStorageNewcomers(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkAppExtras(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkVaultSettings(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkDevTestLab(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkSiteRecovery(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkWebExtras(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkKusto(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkSignalR(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkContainerInstance(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := checkMySQL(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkAPIManagement(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkBatch(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkLogic(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkDevices(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkDataFactory(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkSynapse(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkMachineLearning(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkEventGrid(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkMessaging(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkVirtualNetworkTap(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkAlertProcessingRule(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkSmartDetection(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkLogicConnections(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkMonitorPipeline(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if status, code, msg := a.checkDiagnosticRunCommand(id, body); code != "" {
			writeError(w, status, code, msg)
			return
		}
		status, code, msg, erAfter := a.checkExpressRoute(id, body)
		if code != "" {
			writeError(w, status, code, msg)
			return
		}
		status, code, msg, unchanged := a.checkKeyVault(id, body)
		if code != "" {
			writeError(w, status, code, msg)
			return
		}
		if unchanged != nil {
			writeJSON(w, http.StatusOK, a.render(id, *unchanged))
			return
		}
		if m := mgSubscription.FindStringSubmatch(id); m != nil {
			a.moveSubscription(m[2], key)
		}
		props, _ := body["properties"].(map[string]any)
		if props == nil {
			props = map[string]any{}
		}
		if !propertiesAreAMap(id) {
			props["provisioningState"] = "Succeeded"
		}
		body["properties"] = props
		a.compute(id, body, props)
		status = http.StatusOK
		if _, ok := a.resources[key]; !ok {
			status = http.StatusCreated
		}
		a.setSystemData(key, body)
		res := resource(body)
		a.resources[key] = &res
		a.makeChildren(id, body)
		if after != nil {
			after()
		}
		if erAfter != nil {
			erAfter()
		}
		if a.failing[key] {
			delete(a.failing, key)
			props["provisioningState"] = "Failed"
			writeJSON(w, http.StatusCreated, withState(a.shown(id, a.render(id, res)), "Creating"))
			return
		}
		writeJSON(w, status, a.shown(id, a.render(id, res)))
	case http.MethodDelete:
		if isScheduleRequest(id) {
			writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "A schedule request cannot be deleted; undo it with another request (AdminRemove, SelfDeactivate).")
			return
		}
		if vaultKey.MatchString(id) {
			writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "A key vault key cannot be deleted through Resource Manager; delete it in the vault's data plane.")
			return
		}
		if isManagedHSMKey(id) {
			writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "A managed HSM key cannot be deleted through Resource Manager; delete it in the HSM's data plane.")
			return
		}
		if wpsSharedPLR.MatchString(id) && strings.Contains(strings.ToLower(id), "/replicas/") {
			writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "A replica's shared private link resource cannot be deleted; it is deleted with its replica.")
			return
		}
		if mysqlThreatProtection.MatchString(id) {
			writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "A server's advanced threat protection setting cannot be deleted; it is deleted with its server.")
			return
		}
		if messagingRuleSet.MatchString(id) {
			writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "A namespace's network rule set cannot be deleted; it is deleted with its namespace.")
			return
		}
		if isSmartDetectionRule(id) {
			writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "A smart detection rule cannot be deleted; it lives as long as its component.")
			return
		}
		if synapseUndeletable(id) {
			writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "A Synapse workspace's setting cannot be deleted; it is deleted with its workspace.")
			return
		}
		if undeletableSingleton(id) {
			writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "Access review settings and the subscription policy cannot be deleted; change them with another PUT.")
			return
		}
		if _, ok := a.resources[key]; !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if status, code, msg := a.checkGuardProxyDelete(id); code != "" {
			writeError(w, status, code, msg)
			return
		}
		if soaDeleteRefused(id) {
			writeError(w, http.StatusBadRequest, "BadRequest", "A zone's SOA record set cannot be deleted; it is deleted with its zone.")
			return
		}
		if strings.EqualFold(id, a.tenantRootGroup()) {
			writeError(w, http.StatusBadRequest, "TenantRootGroupCannotBeDeleted", "The tenant root group "+id+" cannot be deleted.")
			return
		}
		if managementGroup.MatchString(id) {
			if child := a.groupChild(key); child != "" {
				writeError(w, http.StatusConflict, "ManagementGroupNotEmpty", "The management group "+id+" has a child, "+child+", and cannot be deleted.")
				return
			}
		}
		if l := a.lockOver(id, ""); l != nil {
			writeScopeLocked(w, r.Method, id, l)
			return
		}
		if l := a.lockUnder(id); l != nil {
			writeScopeLocked(w, r.Method, id, l)
			return
		}
		for k := range a.resources {
			if within(k, key) {
				delete(a.resources, k)
			}
		}
		for k := range a.sharedKeys {
			if within(k, key) {
				delete(a.sharedKeys, k)
			}
		}
		w.WriteHeader(http.StatusOK)
	default:
		writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", r.Method)
	}
}

// exists is whether a scope is there: the tenant root and a subscription
// always are.
func (a *ARM) exists(scope string) bool {
	if scope == "/" || subscriptionScope.MatchString(scope) || a.isLabPolicySet(scope) || a.isFixedParent(scope) {
		return true
	}
	_, ok := a.resources[strings.ToLower(scope)]
	return ok
}

// fixedParents are path pairs that are no resource of their own, so a
// resource under one has no parent to check (patch 0040's fixed segments):
// a Sentinel workspace's threatIntelligence/main (its indicators) and a
// Defender for Cloud location in a resource group, locations/{l} (its JIT
// network access policies). Each is there when the scope above it is.
var fixedParents = regexp.MustCompile(`(?i)^(.+)/providers/(Microsoft\.SecurityInsights/threatIntelligence/main|Microsoft\.(?:Security|Sql|ServiceLinker|ComputeLimit|ComputeBulkActions)/locations/[^/]+|Microsoft\.Features/featureProviders/[^/]+|Microsoft\.MarketplaceOrdering/offerTypes/[^/]+/publishers/[^/]+/offers/[^/]+/plans/[^/]+|Microsoft\.Advisor/recommendations/[^/]+|Microsoft\.Addons/supportProviders/[^/]+|Microsoft\.Capacity/resourceProviders/[^/]+/locations/[^/]+)$`)

// fixedChildParents are such pairs below a resource: an IoT hub's built-in
// endpoint, the Relay namespace of an app's hybrid connection, a labelled SQL
// column, a vulnerability assessment's rule, a group quota's resource provider,
// a vault's backup fabric, a replication fabric's storage classification and an
// API Management notification, a VPN connection's link, a managed instance's
// dropped database and the location of a Resource Graph offering's activation.
var fixedChildParents = regexp.MustCompile(`(?i)^(.+/(?:iothubs|groupquotas|vaults|replicationfabrics|service|workspaces|vpnconnections|managedinstances)/[^/]+|.+/providers/microsoft\.web/sites/[^/]+(?:/slots/[^/]+)?|.+/(?:databases|sqlpools)/[^/]+(?:/vulnerabilityassessments/[^/]+)?|.+/providers/microsoft\.resourcegraph/offerings/[^/]+/(?:ontologies|queryendpoints)/[^/]+)/(?:locations/[^/]+|eventhubendpoints/events|resourceproviders/[^/]+|backupfabrics/azure|replicationstorageclassifications/[^/]+|notifications/[^/]+|vpnlinkconnections/[^/]+|restorabledroppeddatabases/[^/]+|hybridconnectionnamespaces/[^/]+|schemas/[^/]+/tables/[^/]+/columns/[^/]+|sqlvulnerabilityassessments/default|rules/[^/]+)$`)

// tenantFixedParent is such a pair of the tenant, which always exists: the host
// name of its Intune service.
var tenantFixedParent = regexp.MustCompile(`(?i)^/providers/Microsoft\.Intune/locations/[^/]+$`)

// staticSiteBuild is such a pair too: a static web app's build.
var staticSiteBuild = regexp.MustCompile(`(?i)^(.+/providers/microsoft\.web/staticsites/[^/]+)/builds/[^/]+$`)

// isFixedParent is whether scope is a fixed pair under a scope that exists.
func (a *ARM) isFixedParent(scope string) bool {
	m := fixedParents.FindStringSubmatch(scope)
	if m == nil {
		m = apimAIWorkspace.FindStringSubmatch(scope)
	}
	if m == nil {
		m = avsWorkloadNetwork.FindStringSubmatch(scope)
	}
	if m == nil {
		m = fixedChildParents.FindStringSubmatch(scope)
	}
	if m == nil {
		m = staticSiteBuild.FindStringSubmatch(scope)
	}
	return m != nil && a.exists(m[1]) || tenantFixedParent.MatchString(scope)
}

// tenantRootGroup is the ID of the tenant root management group, whose name
// is the tenant's ID.
func (a *ARM) tenantRootGroup() string {
	return "/providers/Microsoft.Management/managementGroups/" + a.tenant()
}

// ensureTenantRootGroup puts the tenant root group in the store unless it is
// there (Azure makes it with the tenant).
func (a *ARM) ensureTenantRootGroup() {
	id := a.tenantRootGroup()
	k := strings.ToLower(id)
	if _, ok := a.resources[k]; ok {
		return
	}
	r := resource{"id": id, "name": a.tenant(), "type": typeOf(id), "properties": map[string]any{
		"displayName": "Tenant Root Group", "tenantId": a.tenant(), "details": map[string]any{},
		"provisioningState": "Succeeded",
	}}
	a.setSystemData(k, r)
	a.resources[k] = &r
}

// groupParent is the ID of the parent group a management group's body names
// (properties.details.parent.id), or "".
func groupParent(r resource) string {
	props, _ := r["properties"].(map[string]any)
	details, _ := props["details"].(map[string]any)
	parent, _ := details["parent"].(map[string]any)
	id, _ := parent["id"].(string)
	return id
}

// checkGroupParent refuses a management group whose named parent does not
// exist or would make a cycle.
func (a *ARM) checkGroupParent(id string, body map[string]any) (code, message string) {
	parent := groupParent(resource(body))
	if parent == "" {
		return "", ""
	}
	if !managementGroup.MatchString(parent) {
		return "InvalidParentGroup", "The parent " + parent + " is not a management group ID."
	}
	if _, ok := a.resources[strings.ToLower(parent)]; !ok {
		return "ParentGroupNotFound", "The parent management group " + parent + " was not found."
	}
	// Walk up from the parent: meeting id is a cycle.
	seen := map[string]bool{}
	for cur := strings.ToLower(parent); cur != "" && !seen[cur]; {
		if cur == strings.ToLower(id) {
			return "CycleInHierarchy", "The management group " + id + " cannot be placed under " + parent + ", its own descendant."
		}
		seen[cur] = true
		r, ok := a.resources[cur]
		if !ok {
			break
		}
		cur = strings.ToLower(groupParent(*r))
	}
	return "", ""
}

// groupChild is the ID of a child of the management group with the given
// lower-case ID (a group naming it as its parent, or a subscription placed
// in it), or "".
func (a *ARM) groupChild(key string) string {
	for k, r := range a.resources {
		if managementGroup.MatchString(k) && strings.ToLower(groupParent(*r)) == key {
			return (*r)["id"].(string)
		}
		if m := mgSubscription.FindStringSubmatch(k); m != nil && strings.ToLower(m[1]) == key {
			return (*r)["id"].(string)
		}
	}
	return ""
}

// moveSubscription takes a subscription out of every group but the one whose
// placement key is given (a subscription is in one group at a time).
func (a *ARM) moveSubscription(subscription, keep string) {
	for k := range a.resources {
		if m := mgSubscription.FindStringSubmatch(k); m != nil && strings.EqualFold(m[2], subscription) && k != keep {
			delete(a.resources, k)
		}
	}
}

// lockOver is a lock on id or a scope above it, of the given level (any
// level when empty).
func (a *ARM) lockOver(id, level string) *lock {
	for _, l := range a.sortedLocks() {
		if within(strings.ToLower(id), strings.ToLower(l.scope)) && (level == "" || l.Properties.Level == level) {
			return l
		}
	}
	return nil
}

// lockUnder is a lock on a scope below id.
func (a *ARM) lockUnder(id string) *lock {
	for _, l := range a.sortedLocks() {
		if within(strings.ToLower(l.scope), strings.ToLower(id)) {
			return l
		}
	}
	return nil
}

func (a *ARM) sortedLocks() []*lock {
	out := make([]*lock, 0, len(a.locks))
	for _, l := range a.locks {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// within is whether id is scope or under it (lower-case IDs).
func within(id, scope string) bool {
	return id == scope || strings.HasPrefix(id, scope+"/")
}

func lastSegment(id string) string {
	return id[strings.LastIndex(id, "/")+1:]
}

// parentOf is the ID without its last two segments (a type and a name): the
// resource group of a resource, the subscription of a resource group.
func parentOf(id string) string {
	parts := strings.Split(strings.Trim(id, "/"), "/")
	if len(parts) < 3 {
		return ""
	}
	// A resource under providers/: .../providers/NS/type/name has the
	// resource group (everything before /providers/) as its parent.
	for i, p := range parts {
		if strings.EqualFold(p, "providers") && i+4 == len(parts) {
			return "/" + strings.Join(parts[:i], "/")
		}
	}
	return "/" + strings.Join(parts[:len(parts)-2], "/")
}

// typeOf is the ARM type of a resource ID: Microsoft.App/managedEnvironments
// for .../providers/Microsoft.App/managedEnvironments/env, with every type
// segment of a child (…/daprComponents/name) appended; resourceGroups for a
// resource group.
func typeOf(id string) string {
	parts := strings.Split(strings.Trim(id, "/"), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if strings.EqualFold(parts[i], "providers") {
			rest := parts[i+1:]
			if len(rest) < 3 {
				break
			}
			types := []string{rest[0]}
			for j := 1; j < len(rest); j += 2 {
				types = append(types, rest[j])
			}
			return strings.Join(types, "/")
		}
	}
	if len(parts) >= 4 && strings.EqualFold(parts[2], "resourcegroups") {
		return "Microsoft.Resources/resourceGroups"
	}
	return ""
}

func writeScopeLocked(w http.ResponseWriter, method, id string, l *lock) {
	writeError(w, http.StatusConflict, "ScopeLocked",
		"The scope '"+id+"' cannot perform "+strings.ToLower(method)+" operation because following scope(s) are locked: '"+l.scope+"'. Please remove the lock and try again.")
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// setSystemData sets body's systemData as Resource Manager does: createdAt
// when the resource is made, kept by every later PUT (whatever the body
// says), and lastModifiedAt on each PUT.
func (a *ARM) setSystemData(key string, body map[string]any) {
	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	stamp := now().UTC().Format(time.RFC3339)
	created := stamp
	if old, ok := a.resources[key]; ok {
		if sd, ok := (*old)["systemData"].(map[string]any); ok {
			if c, ok := sd["createdAt"].(string); ok {
				created = c
			}
		}
	}
	body["systemData"] = map[string]any{"createdAt": created, "lastModifiedAt": stamp}
}
