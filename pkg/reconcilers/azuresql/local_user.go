/*
Copyright (c) Microsoft Corporation.
Licensed under the MIT license.
*/

// Modified by High Five Labs: from Azure Service Operator's
// v2/internal/reconcilers/azuresql/local_user.go. Our User type; ASO's
// framework through pkg/outoftree; the user name is User.AzureName().

package sql

import (
	"context"
	"database/sql"

	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	asosql "github.com/highfivelabs/aso-extensions/apis/sql/v1"
	azuresqlutil "github.com/highfivelabs/aso-extensions/pkg/util/azuresql"
	"github.com/highfivelabs/aso-extensions/pkg/util/dbuser"
)

type localUser struct {
	user       *asosql.User
	kubeClient outoftree.KubeClient
	details    ownerDetails
	log        logr.Logger
}

var _ databaseConnector = &localUser{}

func (u *localUser) CreateOrUpdate(ctx context.Context) error {
	db, err := u.connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	u.log.V(logStatus).Info("Creating/updating AzureSQL local user")

	username := u.user.AzureName()
	password, revision, err := dbuser.SecretValue(ctx, u.kubeClient, u.user.Namespace, u.user.Spec.LocalUser.Password)
	if err != nil {
		return err
	}
	revision = dbuser.PasswordRevision(u.details.userID(username), revision)
	exists, err := azuresqlutil.DoesUserExist(ctx, db, username)
	if err != nil {
		return err
	}
	if !exists || u.user.Status.AppliedPasswordRevision != revision {
		if err := azuresqlutil.CreateOrUpdateUser(ctx, db, username, password); err != nil {
			return eris.Wrap(err, "failed to create/update user")
		}
		u.user.Status.AppliedPasswordRevision = revision
	}

	// Ensure that the roles are set
	err = azuresqlutil.ReconcileUserRoles(ctx, db, username, u.user.Spec.Roles)
	if err != nil {
		return eris.Wrap(err, "ensuring server roles")
	}

	u.log.V(logStatus).Info("Successfully reconciled AzureSQLUser")

	return nil
}

func (u *localUser) Delete(ctx context.Context) error {
	db, err := u.connect(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	// TODO: There's still probably some ways that this user can be deleted but that we don't detect (and
	// TODO: so might cause an error triggering the resource to get stuck).
	// TODO: Cases where the server is in the process of being
	// TODO: deleted (or all system tables have been wiped?) might also exist...
	err = azuresqlutil.DropUser(ctx, db, u.user.AzureName())
	if err != nil {
		return err
	}

	return nil
}

func (u *localUser) username() string {
	return u.user.AzureName()
}

func (u *localUser) Exists(ctx context.Context) (bool, error) {
	return userExists(ctx, u)
}

func (u *localUser) connect(ctx context.Context) (*sql.DB, error) {
	details := u.details
	adminUser := u.user.Spec.LocalUser.ServerAdminUsername
	adminPassword, _, err := dbuser.SecretValue(ctx, u.kubeClient, u.user.Namespace, u.user.Spec.LocalUser.ServerAdminPassword)
	if err != nil {
		return nil, err
	}
	db, err := azuresqlutil.ConnectToDB(ctx, details.fqdn, details.database, azuresqlutil.ServerPort, adminUser, adminPassword)
	if err != nil {
		return nil, eris.Wrapf(
			err,
			"failed to connect database. Server: %s, Database: %s, Port: %d, AdminUser: %s",
			details.fqdn,
			details.database,
			azuresqlutil.ServerPort,
			adminUser,
		)
	}
	return db, nil
}
