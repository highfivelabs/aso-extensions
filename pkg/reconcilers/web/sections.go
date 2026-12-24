// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"context"
	"maps"

	"github.com/go-logr/logr"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	webv1 "github.com/highfivelabs/aso-extensions/apis/web/v20260715"
	"github.com/highfivelabs/aso-extensions/pkg/policy"
	"github.com/highfivelabs/aso-extensions/pkg/webconfig"
)

// appSettings is a SitesConfigAppSettings as a section.
type appSettings struct{ *webv1.SitesConfigAppSettings }

func (s appSettings) object() genruntime.ARMOwnedMetaObject { return s.SitesConfigAppSettings }

func (s appSettings) setID(id string) { s.Status.Id = id }

func (s appSettings) id(ownerID string) (string, error) { return appSection(ownerID, s.AzureName()) }

func (s appSettings) reconcile(ctx context.Context, log logr.Logger, c *webconfig.Client, id string, v values, observe bool) error {
	names, err := reconcileSettings(ctx, log, c, c.ListAppSettings, id, s.Spec.Settings, v, observe)
	if names != nil {
		s.Status.Names = names
	}
	return err
}

func (s appSettings) read(ctx context.Context, c *webconfig.Client, id string) error {
	current, err := c.ListAppSettings(ctx, id)
	if err != nil {
		return err
	}
	s.Status.Names = sortedKeys(current)
	return nil
}

// staticSiteAppSettings is a StaticSitesConfigAppSettings as a section.
type staticSiteAppSettings struct {
	*webv1.StaticSitesConfigAppSettings
}

func (s staticSiteAppSettings) object() genruntime.ARMOwnedMetaObject {
	return s.StaticSitesConfigAppSettings
}

func (s staticSiteAppSettings) setID(id string) { s.Status.Id = id }

func (s staticSiteAppSettings) id(ownerID string) (string, error) {
	return staticSiteSection(ownerID, s.Spec.BuildName, s.AzureName())
}

func (s staticSiteAppSettings) reconcile(ctx context.Context, log logr.Logger, c *webconfig.Client, id string, v values, observe bool) error {
	names, err := reconcileSettings(ctx, log, c, c.ListStaticSiteAppSettings, id, s.Spec.Settings, v, observe)
	if names != nil {
		s.Status.Names = names
	}
	return err
}

func (s staticSiteAppSettings) read(ctx context.Context, c *webconfig.Client, id string) error {
	current, err := c.ListStaticSiteAppSettings(ctx, id)
	if err != nil {
		return err
	}
	s.Status.Names = sortedKeys(current)
	return nil
}

// reconcileSettings reads the app settings of the section id with list and
// PUTs the desired set when it differs. When it only observes, it returns the
// names Azure has, and what differs as an error.
func reconcileSettings(
	ctx context.Context,
	log logr.Logger,
	c *webconfig.Client,
	list func(context.Context, string) (map[string]string, error),
	id string,
	settings []webv1.AppSetting,
	v values,
	observe bool,
) ([]string, error) {
	desired := make(map[string]string, len(settings))
	for _, setting := range settings {
		value, err := v.value(setting.Name, setting.Value, setting.ValueFromSecret, setting.ValueFromConfig, setting.Template)
		if err != nil {
			return nil, err
		}
		desired[setting.Name] = value
	}
	current, err := list(ctx, id)
	if err != nil {
		return nil, err
	}
	if observe {
		return sortedKeys(current), policy.Drifted(changedSettings("spec.settings", current, desired)...)
	}
	if maps.Equal(current, desired) {
		return nil, nil
	}
	log.V(0).Info("Writing the app settings", "names", sortedKeys(desired))
	return nil, c.PutAppSettings(ctx, id, desired)
}

// connectionStrings is a SitesConfigConnectionStrings as a section.
type connectionStrings struct {
	*webv1.SitesConfigConnectionStrings
}

func (s connectionStrings) object() genruntime.ARMOwnedMetaObject {
	return s.SitesConfigConnectionStrings
}

func (s connectionStrings) setID(id string) { s.Status.Id = id }

func (s connectionStrings) id(ownerID string) (string, error) {
	return appSection(ownerID, s.AzureName())
}

func (s connectionStrings) reconcile(ctx context.Context, log logr.Logger, c *webconfig.Client, id string, v values, observe bool) error {
	desired := make(map[string]webconfig.ConnectionString, len(s.Spec.ConnectionStrings))
	for _, cs := range s.Spec.ConnectionStrings {
		value, err := v.value(cs.Name, cs.Value, cs.ValueFromSecret, cs.ValueFromConfig, cs.Template)
		if err != nil {
			return err
		}
		desired[cs.Name] = webconfig.ConnectionString{Value: value, Type: cs.Type}
	}
	current, err := c.ListConnectionStrings(ctx, id)
	if err != nil {
		return err
	}
	if observe {
		s.setConnectionStrings(current)
		return policy.Drifted(changedSettings("spec.connectionStrings", current, desired)...)
	}
	if maps.Equal(current, desired) {
		return nil
	}
	log.V(0).Info("Writing the connection strings", "names", sortedKeys(desired))
	return c.PutConnectionStrings(ctx, id, desired)
}

func (s connectionStrings) read(ctx context.Context, c *webconfig.Client, id string) error {
	current, err := c.ListConnectionStrings(ctx, id)
	if err != nil {
		return err
	}
	s.setConnectionStrings(current)
	return nil
}

func (s connectionStrings) setConnectionStrings(current map[string]webconfig.ConnectionString) {
	s.Status.ConnectionStrings = nil
	for _, name := range sortedKeys(current) {
		s.Status.ConnectionStrings = append(s.Status.ConnectionStrings, webv1.ConnectionStringStatus{Name: name, Type: current[name].Type})
	}
}

func changedSettings[T comparable](field string, got, want map[string]T) []string {
	var changed []string
	for name, desired := range want {
		if current, ok := got[name]; !ok || current != desired {
			changed = append(changed, field+"."+name)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			changed = append(changed, field+"."+name)
		}
	}
	return changed
}
