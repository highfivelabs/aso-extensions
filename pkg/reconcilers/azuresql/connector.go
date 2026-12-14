/*
Copyright (c) Microsoft Corporation.
Licensed under the MIT license.
*/

// Modified by High Five Labs: from Azure Service Operator's
// v2/internal/reconcilers/azuresql/connector.go. Our User type; ASO's
// resolver through pkg/outoftree.

package sql

import (
	"context"
	"database/sql"
	"net/url"
	"strings"

	"github.com/rotisserie/eris"
	ctrlconversion "sigs.k8s.io/controller-runtime/pkg/conversion"

	sqlstorage "github.com/Azure/azure-service-operator/v2/api/sql/v20250101/storage"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	asosql "github.com/highfivelabs/aso-extensions/apis/sql/v1"
	azuresqlutil "github.com/highfivelabs/aso-extensions/pkg/util/azuresql"
)

type Connector interface {
	CreateOrUpdate(ctx context.Context) error
	Delete(ctx context.Context) error
	Exists(ctx context.Context) (bool, error)
}

type databaseConnector interface {
	Connector
	connect(ctx context.Context) (*sql.DB, error)
	username() string
}

func userExists(ctx context.Context, c databaseConnector) (bool, error) {
	db, err := c.connect(ctx)
	if err != nil {
		return false, err
	}
	defer db.Close()
	return azuresqlutil.DoesUserExist(ctx, db, c.username())
}

type ownerDetails struct {
	fqdn     string
	database string
}

func (d ownerDetails) userID(username string) string {
	return "mssql://" + strings.ToLower(d.fqdn) + "/databases/" + url.PathEscape(d.database) + "/users/" + url.PathEscape(username)
}

func getOwnerDetails(ctx context.Context, resourceResolver *outoftree.Resolver, user *asosql.User) (ownerDetails, error) {
	// Get the owner - at this point it must exist
	owner, err := resourceResolver.ResolveOwner(ctx, user)
	if err != nil {
		return ownerDetails{}, err
	}

	// Note that this is not actually possible for this type because we don't allow ARMID references for these owners,
	// but protecting against it here anyway.
	if !owner.FoundKubernetesOwner() {
		return ownerDetails{}, eris.Errorf("user owner must exist in Kubernetes for user %s", user.Name)
	}

	hierarchy, err := resourceResolver.ResolveResourceHierarchy(ctx, owner.Owner)
	if err != nil {
		return ownerDetails{}, err
	}

	var server *sqlstorage.Server
	var database *sqlstorage.ServersDatabase
	for _, object := range hierarchy {
		switch object.(type) {
		case *sqlstorage.Server:
			server = object.(*sqlstorage.Server)
		case *sqlstorage.ServersDatabase:
			database = object.(*sqlstorage.ServersDatabase)
		default:
		}
	}

	if server == nil {
		return ownerDetails{}, eris.New("could not find a value of type Server in the hierarchy")
	}

	if database == nil {
		return ownerDetails{}, eris.New("could not find a value of type ServersDatabase in the hierarchy")
	}

	// Assertion to ensure that this is still the storage type
	// If this doesn't compile, update the version being imported to the new Hub version
	var _ ctrlconversion.Hub = &sqlstorage.ServersDatabase{}
	// Assertion to ensure that this is still the storage type
	// If this doesn't compile, update the version being imported to the new Hub version
	var _ ctrlconversion.Hub = &sqlstorage.Server{}

	// TODO: Possibly we want to source this from a configmap rather than reading it directly off of our parent?
	// TODO: That would work better with https://github.com/Azure/azure-service-operator/issues/2357 as well probably?
	// TODO: Not doing this now as the other SQL users use the parent reference directly and we want to be consistent with them.
	// TODO: If we do support this we can do it in a non-breaking way where we add support for users and move to allow ARM-ID based
	// TODO: owners.
	if server.Status.FullyQualifiedDomainName == nil {
		// This possibly means that the server hasn't finished deploying yet
		err = eris.Errorf("owning Server %q '.status.fullyQualifiedDomainName' not set. Has the server been provisioned successfully?", server.Name)
		return ownerDetails{}, conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonWaitingForOwner)
	}
	serverFQDN := *server.Status.FullyQualifiedDomainName

	return ownerDetails{
		fqdn:     serverFQDN,
		database: database.AzureName(),
	}, nil
}
