// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	dbx "github.com/highfivelabs/aso-extensions/apis/arm/databricks/v20260101"
)

// An access connector with a system-assigned identity; a workspace that uses
// it, its managed resource group by ARM ID; a VNet peering of the workspace;
// and the approval of a private endpoint connection a private endpoint made.
// All are deleted.
func TestDatabricksWorkspace(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "databricks")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")

	connector := &dbx.AccessConnector{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "connector"},
		Spec: dbx.AccessConnector_Spec{
			AzureName: ns + "-ac",
			Owner:     &genruntime.KnownResourceReference{Name: "rg"},
			Location:  ptr("westus"),
			Identity:  &dbx.ManagedServiceIdentity{Type: ptr(dbx.ManagedServiceIdentityType_SystemAssigned)},
		},
	}
	if err := k8s.Create(ctx, connector); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "AccessConnector Ready", ready(connector))
	connectorID := rgID + "/providers/Microsoft.Databricks/accessConnectors/" + ns + "-ac"

	managedRG := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-managed"
	workspace := &dbx.Workspace{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "workspace"},
		Spec: dbx.Workspace_Spec{
			AzureName:                     ns + "-ws",
			Owner:                         &genruntime.KnownResourceReference{Name: "rg"},
			Location:                      ptr("westus"),
			ComputeMode:                   ptr(dbx.ComputeMode_Hybrid),
			Sku:                           &dbx.Sku{Name: ptr("premium")},
			ManagedResourceGroupReference: &genruntime.ResourceReference{ARMID: managedRG},
			AccessConnector: &dbx.WorkspacePropertiesAccessConnector{
				Reference:    &genruntime.ResourceReference{Group: "databricks.azure.hfl.dev", Kind: "AccessConnector", Name: "connector"},
				IdentityType: ptr(dbx.IdentityType_SystemAssigned),
			},
		},
	}
	if err := k8s.Create(ctx, workspace); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "Workspace Ready", ready(workspace))
	workspaceID := rgID + "/providers/Microsoft.Databricks/workspaces/" + ns + "-ws"
	expectResource(t, workspaceID, func(r map[string]any) error {
		p := properties(r)
		ac, _ := p["accessConnector"].(map[string]any)
		if p["managedResourceGroupId"] != managedRG || ac["id"] != connectorID || p["computeMode"] != "Hybrid" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})

	remote := rgID + "/providers/Microsoft.Network/virtualNetworks/hub"
	armFake.AddResource(remote)
	peering := &dbx.WorkspacesVirtualNetworkPeering{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "peering"},
		Spec: dbx.WorkspacesVirtualNetworkPeering_Spec{
			AzureName:                 "to-hub",
			Owner:                     &genruntime.KnownResourceReference{Name: "workspace"},
			AllowVirtualNetworkAccess: ptr(true),
			RemoteVirtualNetwork: &dbx.VirtualNetworkPeeringPropertiesFormatRemoteVirtualNetwork{
				Reference: &genruntime.ResourceReference{ARMID: remote},
			},
		},
	}
	if err := k8s.Create(ctx, peering); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "peering Ready", ready(peering))
	peeringID := workspaceID + "/virtualNetworkPeerings/to-hub"
	expectResource(t, peeringID, func(r map[string]any) error {
		v, _ := properties(r)["remoteVirtualNetwork"].(map[string]any)
		if v["id"] != remote {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})

	// A connection is made by a private endpoint, not by the PUT.
	connectionID := workspaceID + "/privateEndpointConnections/pe-conn"
	armFake.AddResource(connectionID)
	connection := &dbx.WorkspacesPrivateEndpointConnection{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "connection"},
		Spec: dbx.WorkspacesPrivateEndpointConnection_Spec{
			AzureName: "pe-conn",
			Owner:     &genruntime.KnownResourceReference{Name: "workspace"},
			Properties: &dbx.PrivateEndpointConnectionProperties{
				PrivateLinkServiceConnectionState: &dbx.PrivateLinkServiceConnectionState{
					Status: ptr(dbx.PrivateLinkServiceConnectionStatus_Approved),
				},
			},
		},
	}
	if err := k8s.Create(ctx, connection); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "connection Ready", ready(connection))
	expectResource(t, connectionID, func(r map[string]any) error {
		s, _ := properties(r)["privateLinkServiceConnectionState"].(map[string]any)
		if s["status"] != "Approved" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})

	if err := k8s.Delete(ctx, peering); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "peering gone", gone(peering))
	if err := k8s.Delete(ctx, workspace); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "Workspace gone", gone(workspace))
	if armFake.HasResource(workspaceID) {
		t.Fatalf("%s is still in Resource Manager", workspaceID)
	}
}
