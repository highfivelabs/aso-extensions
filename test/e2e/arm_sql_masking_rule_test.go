// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	asosql "github.com/Azure/azure-service-operator/v2/api/sql/v20250101/storage"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	sql "github.com/highfivelabs/aso-extensions/apis/arm/sql/v20250101"
)

// Data masking rules of an Azure SQL database, which Azure returns only in a
// list (patch 0090) and names only by their ID there: three of them, so that
// one is on the list's second page, one changed, and one deleted, which Azure
// has only a PUT for, while the others stay.
func TestSQLDataMaskingRules(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "sql-masking")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	serverID := rgID + "/providers/Microsoft.Sql/servers/sql-" + ns
	dbID := serverID + "/databases/crm"
	for _, id := range []string{rgID, serverID, dbID} {
		armFake.AddResource(id)
	}
	resourceGroup(t, ns, "rg", ns+"-rg")
	srv := &asosql.Server{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "sql"}}
	srv.Spec.AzureName, srv.Spec.Owner = "sql-"+ns, &genruntime.KnownResourceReference{Name: "rg"}
	asoStandIn(t, srv, serverID)
	db := &asosql.ServersDatabase{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "crm"}}
	db.Spec.AzureName, db.Spec.Owner = "crm", &genruntime.KnownResourceReference{Name: "sql"}
	asoStandIn(t, db, dbID)

	policy := &sql.ServersDatabasesDataMaskingPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: ns, Name: "masking",
			Annotations: map[string]string{"serviceoperator.azure.com/reconcile-policy": "detach-on-delete"},
		},
		Spec: sql.ServersDatabasesDataMaskingPolicy_Spec{
			Owner: &genruntime.KnownResourceReference{Name: "crm"}, DataMaskingState: ptr(sql.DataMaskingState("Enabled")),
		},
	}
	objs := []conditioned{policy}
	rules := map[string]*sql.ServersDatabasesDataMaskingPolicyRule{}
	for _, column := range []string{"email", "phone", "ssn"} {
		rules[column] = &sql.ServersDatabasesDataMaskingPolicyRule{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: column},
			Spec: sql.ServersDatabasesDataMaskingPolicyRule_Spec{
				Owner:      &genruntime.KnownResourceReference{Name: "masking"},
				SchemaName: ptr("dbo"), TableName: ptr("people"), ColumnName: ptr(column),
				MaskingFunction: ptr(sql.DataMaskingFunction("Default")),
			},
		}
		objs = append(objs, rules[column])
	}
	for _, o := range objs {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range objs {
		eventually(t, timeout, o.GetName()+" Ready", ready(o))
	}

	// The status is the rule's own item of the list.
	ruleID := dbID + "/dataMaskingPolicies/Default/rules/"
	ssn := rules["ssn"]
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(ssn), ssn); err != nil {
		t.Fatal(err)
	}
	if ssn.Status.ColumnName == nil || *ssn.Status.ColumnName != "ssn" {
		t.Fatalf("status: %+v", ssn.Status)
	}

	if err := change(t, ssn, func(o *sql.ServersDatabasesDataMaskingPolicyRule) {
		o.Spec.MaskingFunction, o.Spec.PrefixSize, o.Spec.SuffixSize, o.Spec.ReplacementString =
			ptr(sql.DataMaskingFunction("Text")), ptr("0"), ptr("4"), ptr("xxx-xx-")
	}); err != nil {
		t.Fatal(err)
	}
	expectResource(t, ruleID+"ssn", func(r map[string]any) error {
		if p := properties(r); p["maskingFunction"] != "Text" || p["suffixSize"] != "4" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})

	if err := k8s.Delete(ctx, rules["email"]); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the rule gone", gone(rules["email"]))
	if armFake.HasResource(ruleID+"email") || !armFake.HasResource(ruleID+"phone") || !armFake.HasResource(ruleID+"ssn") {
		t.Fatal("deleting the object deletes its rule in Azure, and no other")
	}
	for _, o := range []client.Object{rules["phone"], ssn} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
	if err := k8s.Delete(ctx, policy); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the policy gone", gone(policy))
}
