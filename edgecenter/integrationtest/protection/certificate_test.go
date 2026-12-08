//go:build integration

package protection_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"

	protectionSDK "github.com/Edge-Center/edgecenterprotection-go"
	"github.com/Edge-Center/terraform-provider-edgecenter/edgecenter/integrationtest/support"
	protectionmock "github.com/Edge-Center/terraform-provider-edgecenter/edgecenter/integrationtest/support/protection/mock"
	protectionsvc "github.com/Edge-Center/terraform-provider-edgecenter/edgecenter/services/protection"
)

const (
	certBody   = "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----"
	certKey    = "-----BEGIN PRIVATE KEY-----\nMIIE\n-----END PRIVATE KEY-----"
	certExpire = 1893456000
	certStatus = "issued"
)

func certConfig(sslType string) map[string]interface{} {
	return map[string]interface{}{
		protectionsvc.ProtectionCertificateSchemaResource: resourceIDStr,
		protectionsvc.ProtectionCertificateSchemaSSLType:  sslType,
	}
}

func certCustomConfig() map[string]interface{} {
	config := certConfig("custom")
	config[protectionsvc.ProtectionCertificateSchemaSSLCrt] = certBody
	config[protectionsvc.ProtectionCertificateSchemaSSLKey] = certKey

	return config
}

func certParent() *protectionSDK.Resource {
	return &protectionSDK.Resource{
		ID:              resourceID,
		Name:            "protected.example.com",
		Active:          true,
		WAF:             true,
		RedirectToHTTPS: true,
		HTTPS2HTTP:      1,
		IPHash:          1,
		GeoIPMode:       2,
		GeoIPList:       "RU,DE",
		WWWRedir:        1,
		MultipleOrigins: true,
		WidlcardAliases: true,
		TLSEnabled:      []string{"1.2", "1.3"},
		SSLType:         ptr("custom"),
		SSLExpire:       certExpire,
		SSLStatus:       certStatus,
	}
}

func requireSentBody(t *testing.T, want map[string]interface{}, sent *protectionSDK.ResourceSSLUpdateRequest) {
	t.Helper()

	require.NotNil(t, sent)

	wantBody, err := json.Marshal(want)
	require.NoError(t, err)

	body, err := json.Marshal(sent)
	require.NoError(t, err)

	require.JSONEq(t, string(wantBody), string(body))
}

func certCreateCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	var sent *protectionSDK.ResourceSSLUpdateRequest

	mc.Resources.On("UpdateSSL", mock.Anything, resourceID, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(2).(*protectionSDK.ResourceSSLUpdateRequest) }).
		Return(certParent(), nil, nil)
	mc.Resources.On("Get", mock.Anything, resourceID).Return(certParent(), nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "create sends the certificate type and material and none of the parent settings",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)

			requireSentBody(t, map[string]interface{}{
				"ssl_type": "custom", "service_ssl_crt": certBody, "service_ssl_key": certKey,
			}, sent)

			support.RequireStateID(t, state, resourceIDStr)
			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionCertificateSchemaResource:  resourceIDStr,
				protectionsvc.ProtectionCertificateSchemaSSLType:   "custom",
				protectionsvc.ProtectionCertificateSchemaSSLStatus: certStatus,
			})
		},
	}
}

func certCreateLetsEncryptCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	var sent *protectionSDK.ResourceSSLUpdateRequest

	parent := certParent()
	parent.SSLType = ptr("le")
	parent.SSLStatus = "in_progress"
	parent.SSLExpire = 0

	mc.Resources.On("UpdateSSL", mock.Anything, resourceID, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(2).(*protectionSDK.ResourceSSLUpdateRequest) }).
		Return(parent, nil, nil)
	mc.Resources.On("Get", mock.Anything, resourceID).Return(parent, nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "an acme certificate is requested without any certificate material and apply returns before issuance finishes",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: certConfig("le"),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)

			requireSentBody(t, map[string]interface{}{"ssl_type": "le"}, sent)

			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionCertificateSchemaSSLStatus: "in_progress",
			})
		},
	}
}

func certCreateIgnoresMaterialForLetsEncryptCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	var sent *protectionSDK.ResourceSSLUpdateRequest

	parent := certParent()
	parent.SSLType = ptr("le")

	mc.Resources.On("UpdateSSL", mock.Anything, resourceID, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(2).(*protectionSDK.ResourceSSLUpdateRequest) }).
		Return(parent, nil, nil)
	mc.Resources.On("Get", mock.Anything, resourceID).Return(parent, nil, nil)

	config := certConfig("le")
	config[protectionsvc.ProtectionCertificateSchemaSSLCrt] = certBody
	config[protectionsvc.ProtectionCertificateSchemaSSLKey] = certKey

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "certificate material written next to the acme type is dropped without a warning",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: config,
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			require.Nil(t, sent.SSLCert)
			require.Nil(t, sent.SSLKey)
			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionCertificateSchemaSSLCrt: certBody,
			})
		},
	}
}

func certCreateMissingMaterialCase(name, drop, wantErr string) support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	config := certCustomConfig()
	delete(config, drop)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      name,
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: config,
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, fake *protectionmock.MockedProtection) {
			support.RequireOnlyErrorDiags(t, diags)
			support.RequireErrorDiagContains(t, diags, wantErr)
			fake.Resources.AssertNotCalled(t, "UpdateSSL", mock.Anything, mock.Anything, mock.Anything)
		},
	}
}

func certCreateUpdateFailureCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Resources.On("UpdateSSL", mock.Anything, resourceID, mock.Anything).
		Return(nil, nil, fmt.Errorf("api error: certificate and key do not match"))

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "create surfaces the api error of the write",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireOnlyErrorDiags(t, diags)
			support.RequireErrorDiagContains(t, diags, "certificate and key do not match")
			require.Nil(t, state, "state must be nil when create fails")
		},
	}
}

func certCreateReadFailureCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Resources.On("UpdateSSL", mock.Anything, resourceID, mock.Anything).Return(certParent(), nil, nil)
	mc.Resources.On("Get", mock.Anything, resourceID).
		Return(nil, nil, fmt.Errorf("api error: server unavailable"))

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "create reports success and keeps the id when the follow-up read fails",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			support.RequireStateID(t, state, resourceIDStr)
		},
	}
}

func certCreateReadWithoutTypeCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	parent := certParent()
	parent.SSLType = nil
	parent.SSLStatus = ""
	parent.SSLExpire = 0

	mc.Resources.On("UpdateSSL", mock.Anything, resourceID, mock.Anything).Return(certParent(), nil, nil)
	mc.Resources.On("Get", mock.Anything, resourceID).Return(parent, nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "create keeps the id when the follow-up read reports no certificate",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			support.RequireStateID(t, state, resourceIDStr)
		},
	}
}

func certUpdateReadWithoutCertificateCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	parent := certParent()
	parent.SSLType = nil
	parent.SSLStatus = ""
	parent.SSLExpire = 0

	mc.Resources.On("UpdateSSL", mock.Anything, resourceID, mock.Anything).Return(certParent(), nil, nil)
	mc.Resources.On("Get", mock.Anything, resourceID).Return(parent, nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "update keeps the id when the follow-up read reports no certificate",
		Op:           support.OpApply,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    resourceIDStr,
		CurrentState: certCustomConfig(),
		NewConfig:    certConfig("le"),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, fake *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			support.RequireStateID(t, state, resourceIDStr)
			fake.Resources.AssertCalled(t, "UpdateSSL", mock.Anything, resourceID, mock.Anything)
		},
	}
}

func certReadCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Resources.On("Get", mock.Anything, resourceID).Return(certParent(), nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "read fills the certificate status fields from the protected resource",
		Op:           support.OpRead,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    resourceIDStr,
		CurrentState: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			support.RequireStateID(t, state, resourceIDStr)
			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionCertificateSchemaResource:  resourceIDStr,
				protectionsvc.ProtectionCertificateSchemaSSLType:   "custom",
				protectionsvc.ProtectionCertificateSchemaSSLStatus: certStatus,
				protectionsvc.ProtectionCertificateSchemaSSLExpire: "1893456000",
			})
		},
	}
}

func certReadKeepsMaterialFromStateCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Resources.On("Get", mock.Anything, resourceID).Return(certParent(), nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "read never refreshes the certificate or the private key, they stay whatever state already held",
		Op:           support.OpRead,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    resourceIDStr,
		CurrentState: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionCertificateSchemaSSLCrt: certBody,
				protectionsvc.ProtectionCertificateSchemaSSLKey: certKey,
			})
		},
	}
}

func certReadNoTypeCase(name string, sslType *string) support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	parent := certParent()
	parent.SSLType = sslType
	parent.SSLStatus = ""
	parent.SSLExpire = 0

	mc.Resources.On("Get", mock.Anything, resourceID).Return(parent, nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         name,
		Op:           support.OpRead,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    resourceIDStr,
		CurrentState: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			require.Nil(t, state, "a resource without a certificate type must leave the state")
		},
	}
}

func certReadUntypedCertificateCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	parent := certParent()
	parent.SSLType = nil

	mc.Resources.On("Get", mock.Anything, resourceID).Return(parent, nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "a certificate without a type stays in state while the resource reports its expiry",
		Op:           support.OpRead,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    resourceIDStr,
		CurrentState: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			support.RequireStateID(t, state, resourceIDStr)
			require.Empty(t, state.Attributes[protectionsvc.ProtectionCertificateSchemaSSLType])
			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionCertificateSchemaSSLExpire: "1893456000",
			})
		},
	}
}

func certReadAPIFailureCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Resources.On("Get", mock.Anything, resourceID).
		Return(nil, nil, fmt.Errorf("api error: resource doesn't exist"))

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "read surfaces the api error and keeps the id in state",
		Op:           support.OpRead,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    resourceIDStr,
		CurrentState: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireOnlyErrorDiags(t, diags)
			support.RequireErrorDiagContains(t, diags, "resource doesn't exist")
			support.RequireStateID(t, state, resourceIDStr)
		},
	}
}

func certDeleteCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	var sent *protectionSDK.ResourceSSLUpdateRequest

	mc.Resources.On("UpdateSSL", mock.Anything, resourceID, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(2).(*protectionSDK.ResourceSSLUpdateRequest) }).
		Return(certParent(), nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "delete sends a null certificate type and none of the parent settings",
		Op:           support.OpDelete,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    resourceIDStr,
		CurrentState: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			require.Nil(t, state)

			requireSentBody(t, map[string]interface{}{"ssl_type": nil}, sent)
		},
	}
}

func certDeleteAPIFailureCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Resources.On("UpdateSSL", mock.Anything, resourceID, mock.Anything).
		Return(nil, nil, fmt.Errorf("api error: certificate is in use"))

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "delete surfaces the api error and keeps the id in state",
		Op:           support.OpDelete,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    resourceIDStr,
		CurrentState: certCustomConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireOnlyErrorDiags(t, diags)
			support.RequireErrorDiagContains(t, diags, "certificate is in use")
			support.RequireStateID(t, state, resourceIDStr)
		},
	}
}

func TestIntegrationProtectionCertificate_TableDriven(t *testing.T) {
	t.Parallel()

	resource := protectionResource(t, protectionsvc.ProtectionCertificateResource)

	cases := []support.ResourceCase[*protectionmock.MockedProtection]{
		certCreateCase(),
		certCreateLetsEncryptCase(),
		certCreateIgnoresMaterialForLetsEncryptCase(),
		certCreateMissingMaterialCase(
			"a custom certificate without the public part fails at apply time",
			protectionsvc.ProtectionCertificateSchemaSSLCrt,
			"No certificate set for "+resourceIDStr),
		certCreateMissingMaterialCase(
			"a custom certificate without the private key fails at apply time",
			protectionsvc.ProtectionCertificateSchemaSSLKey,
			"No certificate key set for "+resourceIDStr),
		certCreateUpdateFailureCase(),
		certCreateReadFailureCase(),
		certCreateReadWithoutTypeCase(),
		certUpdateReadWithoutCertificateCase(),
		certReadCase(),
		certReadKeepsMaterialFromStateCase(),
		certReadNoTypeCase("a resource without a certificate leaves the state", nil),
		certReadNoTypeCase("a resource with an empty certificate type leaves the state", ptr("")),
		certReadUntypedCertificateCase(),
		certReadAPIFailureCase(),
		certDeleteCase(),
		certDeleteAPIFailureCase(),
	}

	support.RunResourceCases(t, resource, cases, support.DispatchCase[*protectionmock.MockedProtection])
}
