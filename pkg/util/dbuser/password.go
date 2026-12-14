// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package dbuser contains shared helpers for data-plane database users.
package dbuser

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
)

// SecretValue reads the value and its revision from the same Secret snapshot.
// The revision records only Kubernetes metadata, so it can be kept in status.
func SecretValue(ctx context.Context, reader client.Reader, namespace string, ref *genruntime.SecretReference) (value, revision string, err error) {
	if ref == nil {
		return "", "", fmt.Errorf("a password Secret reference is required")
	}
	key := client.ObjectKey{Namespace: namespace, Name: ref.Name}
	var secret corev1.Secret
	if err := reader.Get(ctx, key, &secret); err != nil {
		return "", "", conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonSecretNotFound)
	}
	valueBytes, ok := secret.Data[ref.Key]
	if !ok {
		err := fmt.Errorf("missing key %q in Secret %s", ref.Key, key)
		return "", "", conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonSecretNotFound)
	}
	return string(valueBytes), fmt.Sprintf("%s/%s/%s", secret.UID, secret.ResourceVersion, ref.Key), nil
}

// PasswordRevision scopes the Secret revision to the data-plane user whose
// password was written. Observe can update status.id independently.
func PasswordRevision(userID, secretRevision string) string {
	return userID + "#" + secretRevision
}
