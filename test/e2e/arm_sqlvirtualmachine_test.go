// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	sqlvm "github.com/highfivelabs/aso-extensions/apis/arm/sqlvirtualmachine/v20231001"
)

// A SQL Server VM group whose witness storage key is in a Secret: the key
// goes to Azure and is nowhere in the object, though the fake returns it.
func TestSqlVirtualMachineGroupKey(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "sqlvm")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	const key = "not-a-real-storage-key"
	secret(t, ns, "witness", map[string]string{"key": key})

	group := &sqlvm.SqlVirtualMachineGroup{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "group"},
		Spec: sqlvm.SqlVirtualMachineGroup_Spec{
			Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westus"),
			SqlImageOffer: ptr("SQL2022-WS2022"), SqlImageSku: ptr(sqlvm.SqlVmGroupImageSku_Enterprise),
			WsfcDomainProfile: &sqlvm.WsfcDomainProfile{
				DomainFqdn: ptr("example.com"), StorageAccountUrl: ptr("https://witness.blob.core.windows.net/"),
				StorageAccountPrimaryKey: &genruntime.SecretReference{Name: "witness", Key: "key"},
			},
		},
	}
	if err := k8s.Create(ctx, group); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "SqlVirtualMachineGroup Ready", ready(group))
	id := rgID + "/providers/Microsoft.SqlVirtualMachine/sqlVirtualMachineGroups/group"
	expectResource(t, id, func(r map[string]any) error {
		profile, _ := properties(r)["wsfcDomainProfile"].(map[string]any)
		if profile["storageAccountPrimaryKey"] != key {
			return fmt.Errorf("wsfcDomainProfile: %v", profile)
		}
		return nil
	})
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(group), group); err != nil {
		t.Fatal(err)
	}
	if raw, err := json.Marshal(group); err != nil || strings.Contains(string(raw), key) {
		t.Fatalf("the key is in the object (%v): %s", err, raw)
	}

	if err := k8s.Delete(ctx, group); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "SqlVirtualMachineGroup gone", gone(group))
	if armFake.HasResource(id) {
		t.Fatalf("%s is still in Resource Manager", id)
	}
}
