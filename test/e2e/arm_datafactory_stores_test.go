// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	asodatafactory "github.com/Azure/azure-service-operator/v2/api/datafactory/v20180601/storage"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
)

// adfObject is a Data Factory kind of ours as a user writes it: the kind,
// the object's name and its spec.properties (YAML's shape, here as a map).
type adfObject struct {
	kind, name string
	props      map[string]any
}

// unstructuredOf makes the object owned by the factory "etl" in ns.
func (o adfObject) unstructuredOf(ns string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "datafactory.azure.hfl.dev/v20180601",
		"kind":       o.kind,
		"metadata":   map[string]any{"namespace": ns, "name": o.name},
		"spec":       map[string]any{"owner": map[string]any{"name": "etl"}, "properties": o.props},
	}}
	return u
}

// notReadyUnstructured is nil when obj's Ready condition is not True and its
// message holds text.
func notReadyUnstructured(obj *unstructured.Unstructured, text string) func() error {
	return func() error {
		if err := k8s.Get(context.Background(), client.ObjectKeyFromObject(obj), obj); err != nil {
			return err
		}
		conds, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
		for _, raw := range conds {
			cond, _ := raw.(map[string]any)
			if cond["type"] == "Ready" && cond["status"] != "True" && strings.Contains(fmt.Sprint(cond["message"]), text) {
				return nil
			}
		}
		return fmt.Errorf("no Ready condition with %q: %v", text, conds)
	}
}

// The second batch of linked service and dataset kinds (docs/plan.md f92),
// one kind per type, written as a user writes them (unstructured, the CRD's
// own schema): Azure Files, Table Storage, the managed MySQL and
// PostgreSQL, SQL Managed Instance, SQL Server, Snowflake, S3, Cloud
// Storage, SFTP, a file share, Salesforce, Office 365, ODBC, Functions,
// Batch, Machine Learning, MySQL, PostgreSQL, Data Explorer and AI Search,
// each secret from a Secret (a connection string or SAS URI as a secure
// string, as the typed secrets), reaching the fake as a secure string and in
// no status; then a dataset of each store's tables and files in S3 and on
// SFTP. A SQL Server table naming the managed instance's linked service is
// refused (the fake's store rule), then fixed by a change. Deleted, all go.
func TestDataFactoryStores(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "adfstores")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	factoryID := rgID + "/providers/Microsoft.DataFactory/factories/etl"
	for _, id := range []string{rgID, factoryID, factoryID + "/integrationRuntimes/onprem", factoryID + "/linkedservices/blob"} {
		armFake.AddResource(id)
	}
	resourceGroup(t, ns, "rg", ns+"-rg")
	factory := &asodatafactory.Factory{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "etl"}}
	factory.Spec.AzureName, factory.Spec.Location = "etl", ptr("westus")
	factory.Spec.Owner = &genruntime.KnownResourceReference{Name: "rg"}
	asoStandIn(t, factory, factoryID)

	// One value per secret, each distinct, so a status holding any is found.
	secrets := map[string]string{}
	secure := func(key string) map[string]any {
		secrets[key] = "c2VjcmV0LW9m" + key
		return map[string]any{"secureString": map[string]any{"type": "SecureString", "value": map[string]any{"name": "adf", "key": key}}}
	}
	onprem := map[string]any{"type": "IntegrationRuntimeReference", "referenceName": "onprem"}
	linked := []adfObject{
		{"FactoriesLinkedServiceAzureFileStorage", "files", map[string]any{"type": "AzureFileStorage", "connectionString": secure("files"), "fileShare": "landing"}},
		{"FactoriesLinkedServiceAzureTableStorage", "tables", map[string]any{"type": "AzureTableStorage", "sasUri": secure("tables")}},
		{"FactoriesLinkedServiceAzureMySql", "azmysql", map[string]any{"type": "AzureMySql", "connectionString": secure("azmysql")}},
		{"FactoriesLinkedServiceAzurePostgreSql", "azpg", map[string]any{"type": "AzurePostgreSql", "connectionString": secure("azpg")}},
		{"FactoriesLinkedServiceAzureSqlMI", "sqlmi", map[string]any{"type": "AzureSqlMI", "connectionString": secure("sqlmi")}},
		{"FactoriesLinkedServiceSqlServer", "sqlserver", map[string]any{"type": "SqlServer", "connectionString": secure("sqlserver"), "connectVia": onprem}},
		{"FactoriesLinkedServiceSnowflakeV2", "snowflake", map[string]any{"type": "SnowflakeV2", "accountIdentifier": "example-account",
			"database": "SALES", "warehouse": "ETL_WH", "user": "etl", "authenticationType": "Basic", "password": secure("snowflake")}},
		{"FactoriesLinkedServiceAmazonS3", "s3", map[string]any{"type": "AmazonS3", "accessKeyId": "AKIAEXAMPLE", "secretAccessKey": secure("s3")}},
		{"FactoriesLinkedServiceGoogleCloudStorage", "gcs", map[string]any{"type": "GoogleCloudStorage", "accessKeyId": "GOOGEXAMPLE", "secretAccessKey": secure("gcs")}},
		{"FactoriesLinkedServiceSftp", "sftp", map[string]any{"type": "Sftp", "host": "sftp.example.com", "authenticationType": "Basic", "userName": "etl", "password": secure("sftp")}},
		{"FactoriesLinkedServiceFileServer", "share", map[string]any{"type": "FileServer", "host": `\\files.example.com\share`, "userId": "etl", "password": secure("share"), "connectVia": onprem}},
		{"FactoriesLinkedServiceSalesforceV2", "salesforce", map[string]any{"type": "SalesforceV2", "environmentUrl": "https://example.my.salesforce.com",
			"authenticationType": "OAuth2ClientCredential", "clientId": "etl", "clientSecret": secure("salesforce")}},
		{"FactoriesLinkedServiceOffice365", "o365", map[string]any{"type": "Office365", "office365TenantId": tenantID, "servicePrincipalTenantId": tenantID,
			"servicePrincipalId": "00000000-0000-0000-0000-0000000000b1", "servicePrincipalKey": secure("o365")}},
		{"FactoriesLinkedServiceOdbc", "odbc", map[string]any{"type": "Odbc", "connectionString": secure("odbc"), "authenticationType": "Anonymous", "connectVia": onprem}},
		{"FactoriesLinkedServiceAzureFunction", "functions", map[string]any{"type": "AzureFunction", "functionAppUrl": "https://etl.azurewebsites.net", "functionKey": secure("functions")}},
		{"FactoriesLinkedServiceAzureBatch", "batch", map[string]any{"type": "AzureBatch", "accountName": "etl", "batchUri": "https://etl.westus.batch.azure.com",
			"poolName": "workers", "accessKey": secure("batch"), "linkedServiceName": map[string]any{"type": "LinkedServiceReference", "referenceName": "blob"}}},
		{"FactoriesLinkedServiceAzureMLService", "ml", map[string]any{"type": "AzureMLService", "subscriptionId": subID, "resourceGroupName": ns + "-rg",
			"mlWorkspaceName": "train", "servicePrincipalId": "00000000-0000-0000-0000-0000000000b2", "servicePrincipalKey": secure("ml"), "tenant": tenantID}},
		{"FactoriesLinkedServiceMySql", "mysql", map[string]any{"type": "MySql", "connectionString": secure("mysql"), "connectVia": onprem}},
		{"FactoriesLinkedServicePostgreSqlV2", "pg", map[string]any{"type": "PostgreSqlV2", "server": "pg.example.com", "username": "etl", "database": "orders",
			"authenticationType": "Basic", "sslMode": 2, "connectVia": onprem}},
		{"FactoriesLinkedServiceAzureDataExplorer", "adx", map[string]any{"type": "AzureDataExplorer", "endpoint": "https://etl.westus.kusto.windows.net", "database": "logs",
			"servicePrincipalId": "00000000-0000-0000-0000-0000000000b3", "servicePrincipalKey": secure("adx"), "tenant": tenantID}},
		{"FactoriesLinkedServiceAzureSearch", "search", map[string]any{"type": "AzureSearch", "url": "https://etl.search.windows.net", "key": secure("search")}},
	}
	if err := k8s.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "adf"}, StringData: secrets}); err != nil {
		t.Fatal(err)
	}
	ref := func(name string) map[string]any {
		return map[string]any{"type": "LinkedServiceReference", "referenceName": name}
	}
	table := func(kind, name, ls string, extra map[string]any) adfObject {
		props := map[string]any{"type": strings.TrimPrefix(kind, "FactoriesDataset"), "linkedServiceName": ref(ls)}
		for k, v := range extra {
			props[k] = v
		}
		return adfObject{kind, name, props}
	}
	datasets := []adfObject{
		table("FactoriesDatasetAzureTable", "events", "tables", map[string]any{"tableName": "events"}),
		table("FactoriesDatasetAzureMySqlTable", "azmysql-orders", "azmysql", map[string]any{"table": "orders"}),
		table("FactoriesDatasetAzurePostgreSqlTable", "azpg-orders", "azpg", map[string]any{"schema": "public", "table": "orders"}),
		table("FactoriesDatasetAzureSqlMITable", "sqlmi-orders", "sqlmi", map[string]any{"schema": "dbo", "table": "orders"}),
		// Names the managed instance's linked service at first: refused, then fixed.
		table("FactoriesDatasetSqlServerTable", "onprem-orders", "sqlmi", map[string]any{"schema": "dbo", "table": "orders"}),
		table("FactoriesDatasetSnowflakeV2Table", "snowflake-orders", "snowflake", map[string]any{"schema": "PUBLIC", "table": "ORDERS"}),
		table("FactoriesDatasetSalesforceV2Object", "accounts", "salesforce", map[string]any{"objectApiName": "Account"}),
		table("FactoriesDatasetOffice365Table", "messages", "o365", map[string]any{"tableName": "BasicDataSet_v0.Message_v0"}),
		table("FactoriesDatasetOdbcTable", "odbc-orders", "odbc", map[string]any{"tableName": "orders"}),
		table("FactoriesDatasetMySqlTable", "mysql-orders", "mysql", map[string]any{"tableName": "orders"}),
		table("FactoriesDatasetPostgreSqlV2Table", "pg-orders", "pg", map[string]any{"schema": "public", "table": "orders"}),
		table("FactoriesDatasetAzureDataExplorerTable", "logs", "adx", map[string]any{"table": "Requests"}),
		table("FactoriesDatasetAzureSearchIndex", "products", "search", map[string]any{"indexName": "products"}),
		table("FactoriesDatasetDelimitedText", "s3-landing", "s3", map[string]any{"columnDelimiter": ",",
			"location": map[string]any{"amazonS3Location": map[string]any{"type": "AmazonS3Location", "bucketName": "landing", "folderPath": "daily"}}}),
		table("FactoriesDatasetJson", "sftp-drop", "sftp", map[string]any{
			"location": map[string]any{"sftpLocation": map[string]any{"type": "SftpLocation", "folderPath": "drop"}}}),
	}

	var objs []*unstructured.Unstructured
	for _, o := range linked {
		u := o.unstructuredOf(ns)
		if err := k8s.Create(ctx, u); err != nil {
			t.Fatalf("%s: %v", o.name, err)
		}
		objs = append(objs, u)
	}
	for _, u := range objs {
		eventually(t, timeout, u.GetName()+" Ready", readyUnstructured(u))
	}
	var sqlServerTable *unstructured.Unstructured
	for _, o := range datasets {
		u := o.unstructuredOf(ns)
		if err := k8s.Create(ctx, u); err != nil {
			t.Fatalf("%s: %v", o.name, err)
		}
		objs = append(objs, u)
		if o.name == "onprem-orders" {
			sqlServerTable = u
		}
	}
	for _, u := range objs[len(linked):] {
		if u != sqlServerTable {
			eventually(t, timeout, u.GetName()+" Ready", readyUnstructured(u))
		}
	}
	eventually(t, timeout, "a SQL Server table of the managed instance refused", notReadyUnstructured(sqlServerTable, "needs a SqlServer linked service"))
	if err := change(t, sqlServerTable, func(u *unstructured.Unstructured) {
		if err := unstructured.SetNestedField(u.Object, "sqlserver", "spec", "properties", "linkedServiceName", "referenceName"); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the SQL Server table Ready after the change", readyUnstructured(sqlServerTable))

	// Each secret is a secure string in Azure, and in no status.
	for _, o := range linked {
		for field, v := range o.props {
			m, ok := v.(map[string]any)
			if !ok || m["secureString"] == nil {
				continue
			}
			key := m["secureString"].(map[string]any)["value"].(map[string]any)["key"].(string)
			expectResource(t, factoryID+"/linkedservices/"+o.name, func(r map[string]any) error {
				tp, _ := properties(r)["typeProperties"].(map[string]any)
				s, _ := tp[field].(map[string]any)
				if s["type"] != "SecureString" || s["value"] != secrets[key] {
					return fmt.Errorf("%s: %v", field, tp)
				}
				return nil
			})
		}
	}
	expectResource(t, factoryID+"/datasets/s3-landing", func(r map[string]any) error {
		tp, _ := properties(r)["typeProperties"].(map[string]any)
		loc, _ := tp["location"].(map[string]any)
		if loc["type"] != "AmazonS3Location" || loc["bucketName"] != "landing" {
			return fmt.Errorf("typeProperties: %v", tp)
		}
		return nil
	})
	expectResource(t, factoryID+"/datasets/onprem-orders", func(r map[string]any) error {
		if !strings.Contains(fmt.Sprint(properties(r)["linkedServiceName"]), "sqlserver") {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})
	eventually(t, timeout, "the secrets out of every status", func() error {
		for _, u := range objs {
			if err := k8s.Get(ctx, client.ObjectKeyFromObject(u), u); err != nil {
				return err
			}
			b, err := json.Marshal(u.Object["status"])
			if err != nil {
				return err
			}
			for _, v := range secrets {
				if strings.Contains(string(b), v) {
					return fmt.Errorf("%s's status holds a secret: %s", u.GetName(), b)
				}
			}
		}
		return nil
	})

	for i := len(objs) - 1; i >= 0; i-- {
		if err := k8s.Delete(ctx, objs[i]); err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range objs {
		eventually(t, timeout, u.GetName()+" gone", gone(u))
	}
	for _, o := range append(linked, datasets...) {
		coll := "/linkedservices/"
		if strings.HasPrefix(o.kind, "FactoriesDataset") {
			coll = "/datasets/"
		}
		if armFake.HasResource(factoryID + coll + o.name) {
			t.Errorf("%s%s is still in the fake", coll, o.name)
		}
	}
}
