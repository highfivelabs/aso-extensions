/*
Copyright (c) Microsoft Corporation.
Licensed under the MIT license.
*/

// Modified by High Five Labs: from Azure Service Operator's
// v2/internal/reconcilers/postgresql/postgresql_user_reconciler.go. Our
// User type (dbforpostgresql.azure.hfl.dev); ASO's framework through
// pkg/outoftree (the patch in patches/azure-service-operator/); new: aadUser
// (connect as the server's Entra administrator with the credential ASO
// would use for this object, as ASO's MySQL aad_user.go does, and create
// the role with pgaadauth), databasePrivileges, schemaPrivileges and
// defaultPrivileges (on a connection to each database they name) and their
// status; the user name falls back to metadata.name when azureName is empty
// (ASO's defaulting webhook does that; we run none); a missing roleOptions
// means ASO's default (LOGIN) instead of an error; connectToDB takes the
// database to connect to; ownedDatabases (ownership.go), and on delete the
// user's databases and what it owns in them are reassigned to a NOLOGIN
// role before the role is dropped.

package postgresql

import (
	"context"
	"database/sql"
	"net/url"
	"sort"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	ctrlconversion "sigs.k8s.io/controller-runtime/pkg/conversion"

	dbforpostgressql "github.com/Azure/azure-service-operator/v2/api/dbforpostgresql/v20250801/storage"
	"github.com/Azure/azure-service-operator/v2/pkg/common/annotations"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/core"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	asopostgresql "github.com/highfivelabs/aso-extensions/apis/dbforpostgresql/v1"
	"github.com/highfivelabs/aso-extensions/pkg/util/dbuser"
	postgresqlutil "github.com/highfivelabs/aso-extensions/pkg/util/postgresql"
	"github.com/highfivelabs/aso-extensions/pkg/util/set"
)

// Log levels, as ASO's internal/logging.
const (
	logStatus  = 0
	logVerbose = 2
)

var _ genruntime.Reconciler = &PostgreSQLUserReconciler{}

type PostgreSQLUserReconciler struct {
	outoftree.ARMOwnedResourceReconcilerCommon
	ResourceResolver   *outoftree.Resolver
	CredentialProvider outoftree.CredentialProvider
	Config             outoftree.ConfigValues
}

func NewPostgreSQLUserReconciler(
	kubeClient outoftree.KubeClient,
	resourceResolver *outoftree.Resolver,
	positiveConditions *conditions.PositiveConditionBuilder,
	credentialProvider outoftree.CredentialProvider,
	cfg outoftree.ConfigValues,
) *PostgreSQLUserReconciler {
	return &PostgreSQLUserReconciler{
		ResourceResolver:   resourceResolver,
		CredentialProvider: credentialProvider,
		Config:             cfg,
		ARMOwnedResourceReconcilerCommon: outoftree.ARMOwnedResourceReconcilerCommon{
			ResourceResolver: resourceResolver,
			ReconcilerCommon: outoftree.ReconcilerCommon{
				KubeClient:         kubeClient,
				PositiveConditions: positiveConditions,
			},
		},
	}
}

func (r *PostgreSQLUserReconciler) asUser(obj genruntime.MetaObject) (*asopostgresql.User, error) {
	typedObj, ok := obj.(*asopostgresql.User)
	if !ok {
		return nil, eris.Errorf("cannot modify resource that is not of type *asopostgresql.User. Type is %T", obj)
	}

	return typedObj, nil
}

func (r *PostgreSQLUserReconciler) CreateOrUpdate(
	ctx context.Context,
	log logr.Logger,
	eventRecorder record.EventRecorder,
	obj genruntime.MetaObject,
	_ annotations.ResolvedReconcilePolicies,
) (ctrl.Result, error) {
	user, err := r.asUser(obj)
	if err != nil {
		return ctrl.Result{}, err
	}

	// Augment Log
	log = log.WithValues("azureName", user.AzureName())

	adminPassword, err := r.adminPassword(ctx, user)
	if err != nil {
		return ctrl.Result{}, err
	}

	host, err := r.serverHost(ctx, user)
	if err != nil {
		return ctrl.Result{}, err
	}
	db, err := r.connectToHost(ctx, log, user, adminPassword, host, postgresqlutil.DefaultMaintanenceDatabase)
	if err != nil {
		return ctrl.Result{}, err
	}
	defer db.Close()

	username := user.AzureName()
	id := userID(host, username)

	sqlUser, err := postgresqlutil.FindUserIfExist(ctx, db, username)
	if err != nil {
		return ctrl.Result{}, eris.Wrap(err, "failed to find user")
	}

	if user.Spec.AADUser != nil {
		log.V(logStatus).Info("Creating PostgreSql Entra user")
		if sqlUser == nil {
			sqlUser, err = postgresqlutil.CreateAADUser(ctx, db, username, user.Spec.AADUser.ObjectID, user.Spec.AADUser.PrincipalType)
			if err != nil {
				return ctrl.Result{}, eris.Wrap(err, "failed to create user")
			}
		}
		if err := verifyAADRole(ctx, db, user); err != nil {
			return ctrl.Result{}, conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
		}
	} else {
		log.V(logStatus).Info("Creating PostgreSql user")
		password, revision, err := dbuser.SecretValue(ctx, r.KubeClient, user.Namespace, user.Spec.LocalUser.Password)
		if err != nil {
			return ctrl.Result{}, err
		}
		revision = dbuser.PasswordRevision(id, revision)
		if sqlUser == nil {
			sqlUser, err = postgresqlutil.CreateUser(ctx, db, username, password)
		} else if user.Status.AppliedPasswordRevision != revision {
			err = postgresqlutil.UpdateUser(ctx, db, *sqlUser, password)
		}
		if err != nil {
			return ctrl.Result{}, eris.Wrap(err, "failed to apply user password")
		}
		user.Status.AppliedPasswordRevision = revision
	}
	user.Status.Id = id

	// Ensure that the user role options are set
	err = postgresqlutil.ReconcileUserRoleOptions(ctx, db, *sqlUser, desiredRoleOptions(user))
	if err != nil {
		return ctrl.Result{}, eris.Wrap(err, "ensuring user role options")
	}

	// Ensure that the roles are set
	err = postgresqlutil.ReconcileUserServerRoles(ctx, db, *sqlUser, user.Spec.Roles)
	if err != nil {
		return ctrl.Result{}, eris.Wrap(err, "ensuring server roles")
	}

	// Database ownership comes before privileges: a database the user owns
	// has its privileges managed by ownership, not databasePrivileges.
	if err := reconcileOwnership(ctx, log, eventRecorder, user, db); err != nil {
		return ctrl.Result{}, eris.Wrap(err, "ensuring database ownership")
	}

	// Ensure that the database privileges are exactly the listed ones
	err = postgresqlutil.ReconcileUserDatabasePrivileges(ctx, db, sqlUser.Name, databasePrivileges(user))
	if err != nil {
		return ctrl.Result{}, eris.Wrap(err, "ensuring database privileges")
	}

	// ASO's generic reconciler commits the object after CreateOrUpdate
	// (UpdateStatus runs only when the reconcile policy skips), so the
	// status is written here.
	if err := setAppliedDatabasePrivileges(ctx, db, user); err != nil {
		return ctrl.Result{}, err
	}

	// Schema and default privileges, in each database they name (now or at
	// the last reconcile); this also sets their status.
	if err := r.inDatabases(ctx, log, user, adminPassword, db, modeReconcile); err != nil {
		return ctrl.Result{}, err
	}

	log.V(logStatus).Info("Successfully reconciled PostgreSqlUser")

	return ctrl.Result{}, nil
}

func desiredRoleOptions(user *asopostgresql.User) postgresqlutil.RoleOptions {
	if user.Spec.RoleOptions != nil {
		return postgresqlutil.RoleOptions(*user.Spec.RoleOptions)
	}
	return postgresqlutil.RoleOptions{Login: true}
}

func setAppliedDatabasePrivileges(ctx context.Context, db *sql.DB, user *asopostgresql.User) error {
	applied, err := postgresqlutil.DatabasePrivilegesOf(ctx, db, user.AzureName())
	if err != nil {
		return err
	}
	user.Status.AppliedDatabasePrivileges = nil
	if len(applied) > 0 {
		user.Status.AppliedDatabasePrivileges = make(map[string][]asopostgresql.DatabasePrivilege, len(applied))
		for database, privs := range applied {
			sort.Strings(privs)
			values := make([]asopostgresql.DatabasePrivilege, 0, len(privs))
			for _, p := range privs {
				values = append(values, asopostgresql.DatabasePrivilege(p))
			}
			user.Status.AppliedDatabasePrivileges[database] = values
		}
	}
	return nil
}

// databasePrivileges are spec.databasePrivileges, less the databases the
// user owns (an owner holds every privilege on its database).
func databasePrivileges(user *asopostgresql.User) map[string][]string {
	owned := set.Make(user.Spec.OwnedDatabases...)
	result := make(map[string][]string, len(user.Spec.DatabasePrivileges))
	for database, privs := range user.Spec.DatabasePrivileges {
		if owned.Contains(database) {
			continue
		}
		values := make([]string, 0, len(privs))
		for _, p := range privs {
			values = append(values, string(p))
		}
		result[database] = values
	}
	return result
}

func (r *PostgreSQLUserReconciler) Delete(ctx context.Context, log logr.Logger, eventRecorder record.EventRecorder, obj genruntime.MetaObject) (ctrl.Result, error) {
	user, err := r.asUser(obj)
	if err != nil {
		return ctrl.Result{}, err
	}

	// Augment Log
	log = log.WithValues("azureName", user.AzureName())

	log.V(logStatus).Info("Starting delete of resource")

	// Check that this objects owner still exists
	// This is an optimization to avoid excess requests to Azure.
	_, err = r.ResourceResolver.ResolveOwner(ctx, user)
	if err != nil {
		var typedErr *core.ReferenceNotFound
		if eris.As(err, &typedErr) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	adminPassword, err := r.adminPassword(ctx, user)
	if err != nil {
		return ctrl.Result{}, err
	}

	db, err := r.connectToDB(ctx, log, user, adminPassword, postgresqlutil.DefaultMaintanenceDatabase)
	if err != nil {
		return ctrl.Result{}, err
	}
	defer db.Close()

	// As upstream: a role bound to another principal, or to none, is left
	// alone, and the object is let go.
	if user.Spec.AADUser != nil {
		exists, err := postgresqlutil.DoesUserExist(ctx, db, user.AzureName())
		if err != nil {
			return ctrl.Result{}, err
		}
		if !exists {
			return ctrl.Result{}, nil
		}
		principal, err := postgresqlutil.GetAADPrincipal(ctx, db, user.AzureName())
		if err != nil {
			return ctrl.Result{}, err
		}
		if err := postgresqlutil.VerifyAADPrincipal(user.AzureName(), principal, user.Spec.AADUser.ObjectID, user.Spec.AADUser.PrincipalType); err != nil {
			eventRecorder.Eventf(user, corev1.EventTypeWarning, "RoleNotOwned", "Not dropping role %s: %s", user.AzureName(), err.Error())
			return ctrl.Result{}, nil
		}
	}

	// PostgreSQL refuses to drop a role that holds privileges in any
	// database: revoke its schema and default privileges first, in the
	// databases they name (DropUser revokes its database privileges).
	// Nothing is orphaned: the databases the user owns, with what it owns
	// in them, go to the reassignOwnedTo role first.
	if err := r.reassignAllOwned(ctx, log, eventRecorder, user, adminPassword, db); err != nil {
		return ctrl.Result{}, err
	}

	if err := r.inDatabases(ctx, log, user, adminPassword, db, modeRevokeAll); err != nil {
		return ctrl.Result{}, err
	}

	// TODO: There's still probably some ways that this user can be deleted but that we don't detect (and
	// TODO: so might cause an error triggering the resource to get stuck).
	// TODO: We check for owner not existing above, but cases where the server is in the process of being
	// TODO: deleted (or all system tables have been wiped?) might also exist...
	err = postgresqlutil.DropUser(ctx, db, user.AzureName())
	if err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

func (r *PostgreSQLUserReconciler) Claim(ctx context.Context, log logr.Logger, eventRecorder record.EventRecorder, obj genruntime.MetaObject) error {
	user, err := r.asUser(obj)
	if err != nil {
		return err
	}

	err = r.ClaimResource(ctx, log, user)
	if err != nil {
		return err
	}

	return nil
}

func (r *PostgreSQLUserReconciler) UpdateStatus(
	ctx context.Context,
	log logr.Logger,
	eventRecorder record.EventRecorder,
	obj genruntime.MetaObject,
	_ annotations.ResolvedReconcilePolicies,
) error {
	return r.readStatus(ctx, log, obj, false)
}

func (r *PostgreSQLUserReconciler) Observe(ctx context.Context, log logr.Logger, obj genruntime.MetaObject) error {
	return r.readStatus(ctx, log, obj, true)
}

func (r *PostgreSQLUserReconciler) readStatus(ctx context.Context, log logr.Logger, obj genruntime.MetaObject, observe bool) error {
	user, err := r.asUser(obj)
	if err != nil {
		return err
	}

	adminPassword, err := r.adminPassword(ctx, user)
	if err != nil {
		return err
	}

	host, err := r.serverHost(ctx, user)
	if err != nil {
		return err
	}
	db, err := r.connectToHost(ctx, log, user, adminPassword, host, postgresqlutil.DefaultMaintanenceDatabase)
	if err != nil {
		return err
	}
	defer db.Close()

	exists, err := postgresqlutil.DoesUserExist(ctx, db, user.AzureName())
	if err != nil {
		return err
	}

	if !exists {
		err = eris.Errorf("user %s does not exist", user.AzureName())
		err = conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonAzureResourceNotFound)
		return err
	}

	user.Status.Id = userID(host, user.AzureName())
	if err := setAppliedDatabasePrivileges(ctx, db, user); err != nil {
		return err
	}
	previouslyOwned := user.Status.OwnedDatabases
	if err := setOwnedDatabases(ctx, db, user, previouslyOwned...); err != nil {
		return err
	}
	if err := r.inDatabases(ctx, log, user, adminPassword, db, modeRead); err != nil {
		return err
	}
	if observe {
		return observedDrift(ctx, db, user)
	}
	return nil
}

func userID(server, role string) string {
	return "postgresql://" + strings.ToLower(server) + "/roles/" + url.PathEscape(role)
}

func (r *PostgreSQLUserReconciler) serverHost(ctx context.Context, user *asopostgresql.User) (string, error) {
	// Get the owner - at this point it must exist
	ownerDetails, err := r.ResourceResolver.ResolveOwner(ctx, user)
	if err != nil {
		return "", eris.Wrapf(err, "resolving owner for user %s", user.Name)
	}

	// Note that this is not actually possible for this type because we don't allow ARMID references for these owners,
	// but protecting against it here anyway.
	if !ownerDetails.FoundKubernetesOwner() {
		return "", eris.Errorf("user owner must exist in Kubernetes for user %s", user.Name)
	}

	flexibleServer, ok := ownerDetails.Owner.(*dbforpostgressql.FlexibleServer)
	if !ok {
		return "", eris.Errorf("owner was not type FlexibleServer, instead: %T", ownerDetails)
	}
	// Assertion to ensure that this is still the storage type
	// If this doesn't compile, update the version being imported to the new Hub version
	var _ ctrlconversion.Hub = &dbforpostgressql.FlexibleServer{}

	if flexibleServer.Status.FullyQualifiedDomainName == nil {
		// This possibly means that the server hasn't finished deploying yet
		err = eris.Errorf("owning Flexibleserver %q '.status.fullyQualifiedDomainName' not set. Has the server been provisioned successfully?", flexibleServer.Name)
		return "", conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonWaitingForOwner)
	}
	return *flexibleServer.Status.FullyQualifiedDomainName, nil
}

func (r *PostgreSQLUserReconciler) adminPassword(ctx context.Context, user *asopostgresql.User) (string, error) {
	if user.Spec.LocalUser == nil {
		return "", nil
	}
	password, _, err := dbuser.SecretValue(ctx, r.KubeClient, user.Namespace, user.Spec.LocalUser.ServerAdminPassword)
	return password, err
}

func (r *PostgreSQLUserReconciler) connectToDB(ctx context.Context, log logr.Logger, user *asopostgresql.User, adminPassword string, database string) (*sql.DB, error) {
	host, err := r.serverHost(ctx, user)
	if err != nil {
		return nil, err
	}
	return r.connectToHost(ctx, log, user, adminPassword, host, database)
}

func (r *PostgreSQLUserReconciler) connectToHost(ctx context.Context, log logr.Logger, user *asopostgresql.User, adminPassword string, serverFQDN, database string) (*sql.DB, error) {
	if user.Spec.AADUser != nil {
		return r.connectToDBAAD(ctx, log, user, serverFQDN, database)
	}

	// Admin User
	adminUser := user.Spec.LocalUser.ServerAdminUsername

	// Connect to the DB
	db, err := postgresqlutil.ConnectToDB(ctx, serverFQDN, database, postgresqlutil.ServerPort, adminUser, adminPassword)
	if err != nil {
		return nil, eris.Wrapf(
			err,
			"failed to connect database. Server: %s, Database: %s, Port: %d, AdminUser: %s",
			serverFQDN,
			database,
			postgresqlutil.ServerPort,
			adminUser,
		)
	}

	return db, nil
}

// connectToDBAAD signs in as the server's Entra administrator with the
// credential ASO's credential provider picks for this object, as ASO's
// MySQL connectToDBAAD does.
func (r *PostgreSQLUserReconciler) connectToDBAAD(ctx context.Context, log logr.Logger, user *asopostgresql.User, fqdn string, database string) (*sql.DB, error) {
	adminUser := user.Spec.AADUser.ServerAdminUsername
	if len(adminUser) == 0 {
		return nil, eris.Errorf("AAD User must specify $.spec.aadUser.serverAdminUsername")
	}

	credential, err := r.CredentialProvider.GetCredential(ctx, user)
	if err != nil {
		return nil, eris.Wrapf(err, "failed to get credential")
	}
	token, err := credential.TokenCredential().GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{postgresqlutil.EntraScope}})
	if err != nil {
		return nil, eris.Wrap(err, "failed to get token from credential")
	}
	log.V(logVerbose).Info("Retrieved token for PostgreSQL", "scope", postgresqlutil.EntraScope, "expires", token.ExpiresOn, "credentialFrom", credential.CredentialFrom())

	db, err := postgresqlutil.ConnectToDBAAD(ctx, fqdn, database, postgresqlutil.ServerPort, adminUser, token.Token)
	if err != nil {
		return nil, eris.Wrapf(
			err,
			"failed to connect database. Server: %s, Database: %s, Port: %d, AdminUser: %s",
			fqdn,
			database,
			postgresqlutil.ServerPort,
			adminUser,
		)
	}

	return db, nil
}

// verifyAADRole applies the pinned upstream principal ownership check before mutation.
func verifyAADRole(ctx context.Context, db *sql.DB, user *asopostgresql.User) error {
	principal, err := postgresqlutil.GetAADPrincipal(ctx, db, user.AzureName())
	if err != nil {
		return err
	}
	return postgresqlutil.VerifyAADPrincipal(user.AzureName(), principal, user.Spec.AADUser.ObjectID, user.Spec.AADUser.PrincipalType)
}
