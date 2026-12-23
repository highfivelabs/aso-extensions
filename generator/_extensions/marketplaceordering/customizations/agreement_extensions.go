// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"context"

	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	arm "github.com/highfivelabs/aso-extensions/apis/arm/marketplaceordering/v20210101/arm"
)

var _ extensions.ARMResourceModifier = &AgreementExtension{}

// ModifyARMResource sends back the terms Azure has for the plan with the
// answer the user gives: a PUT must carry the signature of the current terms,
// which a GET returns, whether or not they are accepted. What the spec says of
// the terms is sent as it is, so a user who names a signature accepts those
// terms and no later ones.
func (extension *AgreementExtension) ModifyARMResource(
	ctx context.Context,
	armClient *outoftree.GenericClient,
	armObj genruntime.ARMResource,
	obj genruntime.ARMMetaObject,
	kubeClient outoftree.KubeClient,
	resolver *outoftree.Resolver,
	log logr.Logger,
) (genruntime.ARMResource, error) {
	spec, ok := armObj.Spec().(*arm.OfferTypes_Publishers_Offers_Plans_Agreement_Spec)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T", armObj.Spec())
	}
	apiVersion, err := genruntime.GetAPIVersion(obj, kubeClient.Scheme())
	if err != nil {
		return nil, eris.Wrapf(err, "getting the API version of %s", obj.GetName())
	}
	var current struct {
		Properties *arm.AgreementProperties `json:"properties"`
	}
	if _, err = armClient.GetByID(ctx, armObj.GetID(), apiVersion, &current); err != nil {
		return nil, eris.Wrapf(err, "getting the terms of %q", armObj.GetID())
	}
	if current.Properties == nil {
		return nil, eris.Errorf("Azure has no terms for %q", armObj.GetID())
	}
	if spec.Properties == nil {
		spec.Properties = &arm.AgreementProperties{}
	}
	terms, wanted := current.Properties, spec.Properties
	for _, field := range []struct{ to, from **string }{
		{&wanted.Publisher, &terms.Publisher},
		{&wanted.Product, &terms.Product},
		{&wanted.Plan, &terms.Plan},
		{&wanted.LicenseTextLink, &terms.LicenseTextLink},
		{&wanted.PrivacyPolicyLink, &terms.PrivacyPolicyLink},
		{&wanted.MarketplaceTermsLink, &terms.MarketplaceTermsLink},
		{&wanted.RetrieveDatetime, &terms.RetrieveDatetime},
		{&wanted.Signature, &terms.Signature},
	} {
		if *field.to == nil {
			*field.to = *field.from
		}
	}
	return armObj, nil
}
