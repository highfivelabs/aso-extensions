// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package postgresql

import (
	"context"
	"database/sql"
	"maps"

	pgv1 "github.com/highfivelabs/aso-extensions/apis/dbforpostgresql/v1"
	"github.com/highfivelabs/aso-extensions/pkg/policy"
	postgresqlutil "github.com/highfivelabs/aso-extensions/pkg/util/postgresql"
	"github.com/highfivelabs/aso-extensions/pkg/util/set"
)

func observedDrift(ctx context.Context, db *sql.DB, user *pgv1.User) error {
	var fields []string
	role := postgresqlutil.SQLUser{Name: user.AzureName()}
	roles, err := postgresqlutil.GetUserServerRoles(ctx, db, role)
	if err != nil {
		return err
	}
	if !roles.Equals(set.Make(user.Spec.Roles...)) {
		fields = append(fields, "spec.roles")
	}
	options, err := postgresqlutil.GetUserRoleOptions(ctx, db, role)
	if err != nil {
		return err
	}
	if *options != desiredRoleOptions(user) {
		fields = append(fields, "spec.roleOptions")
	}
	if !set.Make(user.Spec.OwnedDatabases...).Equals(set.Make(user.Status.OwnedDatabases...)) {
		fields = append(fields, "spec.ownedDatabases")
	}

	equal, err := equalGrants(databasePrivileges(user), user.Status.AppliedDatabasePrivileges, postgresqlutil.NormalizeDatabasePrivileges)
	if err != nil {
		return err
	}
	if !equal {
		fields = append(fields, "spec.databasePrivileges")
	}

	for database, grants := range user.Spec.SchemaPrivileges {
		equal, err := equalGrants(schemaPrivileges(grants), user.Status.AppliedSchemaPrivileges[database], postgresqlutil.NormalizeSchemaPrivileges)
		if err != nil {
			return err
		}
		if !equal {
			fields = append(fields, "spec.schemaPrivileges."+database)
		}
	}
	for database := range user.Status.AppliedSchemaPrivileges {
		if _, specified := user.Spec.SchemaPrivileges[database]; !specified {
			fields = append(fields, "spec.schemaPrivileges."+database)
		}
	}

	if len(user.Spec.DefaultPrivileges) > 0 || len(user.Status.AppliedDefaultPrivileges) > 0 {
		equal, err := equalDefaultGrants(ctx, db, user)
		if err != nil {
			return err
		}
		if !equal {
			fields = append(fields, "spec.defaultPrivileges")
		}
	}
	return policy.Drifted(fields...)
}

func equalGrants[T ~string](desired map[string][]string, current map[string][]T, normalize func([]string) (set.Set[string], error)) (bool, error) {
	want := make(map[string]set.Set[string])
	for name, grants := range desired {
		normalized, err := normalize(grants)
		if err != nil {
			return false, err
		}
		if len(normalized) > 0 {
			want[name] = normalized
		}
	}
	got := make(map[string]set.Set[string])
	for name, grants := range current {
		values := set.Make[string]()
		for _, grant := range grants {
			values.Add(string(grant))
		}
		if len(values) > 0 {
			got[name] = values
		}
	}
	return maps.EqualFunc(want, got, set.AreEqual[string]), nil
}

func equalDefaultGrants(ctx context.Context, db *sql.DB, user *pgv1.User) (bool, error) {
	var version int
	if err := db.QueryRowContext(ctx, "SELECT current_setting('server_version_num')::int").Scan(&version); err != nil {
		return false, err
	}
	type grantKey struct{ database, schema, forRole, objectType string }
	want := make(map[grantKey]set.Set[string])
	for _, spec := range user.Spec.DefaultPrivileges {
		key := grantKey{spec.Database, spec.Schema, spec.ForRole, string(spec.ObjectType)}
		names := make([]string, 0, len(spec.Privileges))
		for _, privilege := range spec.Privileges {
			names = append(names, string(privilege))
		}
		grants, err := postgresqlutil.NormalizeDefaultPrivileges(key.objectType, names, version)
		if err != nil {
			return false, err
		}
		if len(grants) > 0 {
			if want[key] == nil {
				want[key] = set.Make[string]()
			}
			want[key].AddAll(grants)
		}
	}
	got := make(map[grantKey]set.Set[string])
	for _, applied := range user.Status.AppliedDefaultPrivileges {
		key := grantKey{applied.Database, applied.Schema, applied.ForRole, applied.ObjectType}
		got[key] = set.Make(applied.Privileges...)
	}
	return maps.EqualFunc(want, got, set.AreEqual[string]), nil
}
