//go:build integration

package protection_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"

	protectionSDK "github.com/Edge-Center/edgecenterprotection-go"
	"github.com/Edge-Center/terraform-provider-edgecenter/edgecenter/integrationtest/support"
	protectionmock "github.com/Edge-Center/terraform-provider-edgecenter/edgecenter/integrationtest/support/protection/mock"
	protectionsvc "github.com/Edge-Center/terraform-provider-edgecenter/edgecenter/services/protection"
)

const (
	originIP      = "203.0.113.10"
	originNewIP   = "203.0.113.11"
	originOtherIP = "203.0.113.12"
	originComment = "primary backend"

	otherOriginID int64 = 8
)

func originConfig() map[string]interface{} {
	return map[string]interface{}{
		protectionsvc.ProtectionOriginSchemaResource:    resourceIDStr,
		protectionsvc.ProtectionOriginSchemaIP:          originIP,
		protectionsvc.ProtectionOriginSchemaMode:        "primary",
		protectionsvc.ProtectionOriginSchemaWeight:      100,
		protectionsvc.ProtectionOriginSchemaMaxFails:    2,
		protectionsvc.ProtectionOriginSchemaFailTimeout: 3,
		protectionsvc.ProtectionOriginSchemaComment:     originComment,
	}
}

func originRemote() *protectionSDK.Origin {
	return &protectionSDK.Origin{
		ID:          childID,
		IP:          originIP,
		Mode:        "primary",
		Weight:      100,
		MaxFails:    2,
		FailTimeout: 3,
		Comment:     originComment,
	}
}

func otherOrigin(mode, ip string) protectionSDK.Origin {
	return protectionSDK.Origin{ID: otherOriginID, IP: ip, Mode: mode}
}

func originCreateCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	var sent *protectionSDK.OriginCreateRequest

	mc.Origins.On("Create", mock.Anything, resourceID, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(2).(*protectionSDK.OriginCreateRequest) }).
		Return(originRemote(), nil, nil)
	mc.Origins.On("Get", mock.Anything, resourceID, childID).Return(originRemote(), nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "create sends every attribute and builds a composite id",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: originConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)

			require.NotNil(t, sent)
			require.Equal(t, originIP, sent.IP)
			require.Equal(t, "primary", sent.Mode)
			require.Equal(t, 100, sent.Weight)
			require.Equal(t, 2, sent.MaxFails)
			require.Equal(t, 3, sent.FailTimeout)
			require.Equal(t, originComment, sent.Comment)

			support.RequireStateID(t, state, compositeID)
			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionOriginSchemaResource: resourceIDStr,
				protectionsvc.ProtectionOriginSchemaIP:       originIP,
				protectionsvc.ProtectionOriginSchemaWeight:   "100",
			})
		},
	}
}

func originCreateZeroTuningCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	var sent *protectionSDK.OriginCreateRequest

	remote := originRemote()
	remote.Weight = 1
	remote.MaxFails = 0
	remote.FailTimeout = 10
	remote.Comment = ""

	mc.Origins.On("Create", mock.Anything, resourceID, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(2).(*protectionSDK.OriginCreateRequest) }).
		Return(remote, nil, nil)
	mc.Origins.On("Get", mock.Anything, resourceID, childID).Return(remote, nil, nil)

	config := originConfig()
	config[protectionsvc.ProtectionOriginSchemaWeight] = 0
	config[protectionsvc.ProtectionOriginSchemaMaxFails] = 0
	config[protectionsvc.ProtectionOriginSchemaFailTimeout] = 0
	config[protectionsvc.ProtectionOriginSchemaComment] = ""

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "zero max fails and an empty comment reach the wire, zero weight and fail timeout do not",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: config,
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)

			require.NotNil(t, sent)
			requireOriginBodyField(t, sent, "origin_max_fails", "0")
			requireOriginBodyField(t, sent, "origin_comment", `""`)
			requireOriginBodyField(t, sent, "origin_weight", "")
			requireOriginBodyField(t, sent, "origin_fail_timeout", "")

			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionOriginSchemaWeight:      "1",
				protectionsvc.ProtectionOriginSchemaMaxFails:    "0",
				protectionsvc.ProtectionOriginSchemaFailTimeout: "10",
				protectionsvc.ProtectionOriginSchemaComment:     "",
			})
		},
	}
}

func originCreateUnsetTuningCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	var sent *protectionSDK.OriginCreateRequest

	remote := originRemote()
	remote.MaxFails = 5
	remote.Comment = ""

	mc.Origins.On("Create", mock.Anything, resourceID, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(2).(*protectionSDK.OriginCreateRequest) }).
		Return(remote, nil, nil)
	mc.Origins.On("Get", mock.Anything, resourceID, childID).Return(remote, nil, nil)

	config := originConfig()
	delete(config, protectionsvc.ProtectionOriginSchemaMaxFails)
	delete(config, protectionsvc.ProtectionOriginSchemaComment)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "unset max fails and comment are left to the api defaults",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: config,
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)

			require.NotNil(t, sent)
			requireOriginBodyField(t, sent, "origin_max_fails", "")
			requireOriginBodyField(t, sent, "origin_comment", "")

			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionOriginSchemaMaxFails: "5",
			})
		},
	}
}

func requireOriginBodyField(t *testing.T, req *protectionSDK.OriginCreateRequest, key, want string) {
	t.Helper()

	body, err := json.Marshal(req)
	require.NoError(t, err)

	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(body, &fields))

	got, sent := fields[key]
	if want == "" {
		require.Falsef(t, sent, "%s must be absent from %s", key, body)
		return
	}

	require.Truef(t, sent, "%s must be present in %s", key, body)
	require.Equal(t, want, string(got))
}

func originCreateAPIFailureCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Origins.On("Create", mock.Anything, resourceID, mock.Anything).
		Return(nil, nil, fmt.Errorf("api error: origin ip is already used"))

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "create surfaces the api error",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: originConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, fake *protectionmock.MockedProtection) {
			support.RequireOnlyErrorDiags(t, diags)
			support.RequireErrorDiagContains(t, diags, "origin ip is already used")
			require.Nil(t, state, "state must be nil when create fails")
			fake.Origins.AssertNotCalled(t, "Get", mock.Anything, mock.Anything, mock.Anything)
		},
	}
}

func originCreateReadFailureCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Origins.On("Create", mock.Anything, resourceID, mock.Anything).Return(originRemote(), nil, nil)
	mc.Origins.On("Get", mock.Anything, resourceID, childID).
		Return(nil, nil, fmt.Errorf("api error: server unavailable"))

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:      "create reports success and keeps the composite id when the follow-up read fails",
		Op:        support.OpApply,
		Prepare:   func() *protectionmock.MockedProtection { return mc },
		NewConfig: originConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			support.RequireStateID(t, state, compositeID)
		},
	}
}

func originReadCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	remote := originRemote()
	remote.Mode = "backup"
	remote.Weight = 55

	mc.Origins.On("Get", mock.Anything, resourceID, childID).Return(remote, nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "read overwrites every attribute with what the api reports",
		Op:           support.OpRead,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    compositeID,
		CurrentState: originConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionOriginSchemaResource:    resourceIDStr,
				protectionsvc.ProtectionOriginSchemaIP:          originIP,
				protectionsvc.ProtectionOriginSchemaMode:        "backup",
				protectionsvc.ProtectionOriginSchemaWeight:      "55",
				protectionsvc.ProtectionOriginSchemaMaxFails:    "2",
				protectionsvc.ProtectionOriginSchemaFailTimeout: "3",
				protectionsvc.ProtectionOriginSchemaComment:     originComment,
			})
		},
	}
}

func originReadAPIFailureCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Origins.On("Get", mock.Anything, resourceID, childID).
		Return(nil, nil, fmt.Errorf("api error: origin doesn't exist"))

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "read surfaces the api error and keeps the id in state",
		Op:           support.OpRead,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    compositeID,
		CurrentState: originConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireOnlyErrorDiags(t, diags)
			support.RequireErrorDiagContains(t, diags, "origin doesn't exist")
			support.RequireStateID(t, state, compositeID)
		},
	}
}

func originReadMalformedIDCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "read rejects an id without a separator",
		Op:           support.OpRead,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    resourceIDStr,
		CurrentState: originConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, fake *protectionmock.MockedProtection) {
			support.RequireOnlyErrorDiags(t, diags)
			support.RequireErrorDiagContains(t, diags, "wrong input id")
			fake.Origins.AssertNotCalled(t, "Get", mock.Anything, mock.Anything, mock.Anything)
		},
	}
}

func originUpdateCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	var sent *protectionSDK.OriginCreateRequest

	remote := originRemote()
	remote.Mode = "down"

	mc.Origins.On("Update", mock.Anything, resourceID, childID, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(3).(*protectionSDK.OriginCreateRequest) }).
		Return(remote, nil, nil)
	mc.Origins.On("Get", mock.Anything, resourceID, childID).Return(remote, nil, nil)

	config := originConfig()
	config[protectionsvc.ProtectionOriginSchemaMode] = "down"

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "changing the mode updates the origin in place and resends every other attribute",
		Op:           support.OpApply,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    compositeID,
		CurrentState: originConfig(),
		NewConfig:    config,
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, fake *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)

			require.NotNil(t, sent)
			require.Equal(t, "down", sent.Mode)
			require.Equal(t, originIP, sent.IP)
			require.Equal(t, 100, sent.Weight)

			support.RequireStateID(t, state, compositeID)
			fake.Origins.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything, mock.Anything)
		},
	}
}

func originUpdateToZeroCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	var sent *protectionSDK.OriginCreateRequest

	remote := originRemote()
	remote.MaxFails = 0

	mc.Origins.On("Update", mock.Anything, resourceID, childID, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(3).(*protectionSDK.OriginCreateRequest) }).
		Return(remote, nil, nil)
	mc.Origins.On("Get", mock.Anything, resourceID, childID).Return(remote, nil, nil)

	config := originConfig()
	config[protectionsvc.ProtectionOriginSchemaMaxFails] = 0

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "lowering max fails to zero reaches the wire",
		Op:           support.OpApply,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    compositeID,
		CurrentState: originConfig(),
		NewConfig:    config,
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)

			require.NotNil(t, sent)
			requireOriginBodyField(t, sent, "origin_max_fails", "0")

			support.RequireStateAttrs(t, state, map[string]string{
				protectionsvc.ProtectionOriginSchemaMaxFails: "0",
			})
		},
	}
}

func originReplaceOnIPChangeCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	remote := originRemote()
	remote.IP = originNewIP

	mc.Origins.On("List", mock.Anything, resourceID, mock.Anything).
		Return([]protectionSDK.Origin{*originRemote()}, nil, nil)
	mc.Origins.On("Delete", mock.Anything, resourceID, childID).Return(nil, nil)
	mc.Origins.On("Create", mock.Anything, resourceID, mock.Anything).Return(remote, nil, nil)
	mc.Origins.On("Get", mock.Anything, resourceID, childID).Return(remote, nil, nil)

	config := originConfig()
	config[protectionsvc.ProtectionOriginSchemaIP] = originNewIP

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "changing the ip of the only origin destroys it and creates a new one",
		Op:           support.OpApply,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    compositeID,
		CurrentState: originConfig(),
		NewConfig:    config,
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, fake *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			support.RequireStateID(t, state, compositeID)
			fake.Origins.AssertCalled(t, "Delete", mock.Anything, resourceID, childID)
			fake.Origins.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		},
	}
}

func originUpdateIPInPlaceCase() support.ResourceCase[*protectionmock.MockedProtection] {
	const newID = childID + 10

	mc := protectionmock.NewMockedProtection()

	var sent *protectionSDK.OriginCreateRequest

	remote := originRemote()
	remote.ID = newID
	remote.IP = originNewIP

	mc.Origins.On("List", mock.Anything, resourceID, mock.Anything).
		Return([]protectionSDK.Origin{*originRemote(), otherOrigin("backup", originOtherIP)}, nil, nil)
	mc.Origins.On("Update", mock.Anything, resourceID, childID, mock.Anything).
		Run(func(args mock.Arguments) { sent = args.Get(3).(*protectionSDK.OriginCreateRequest) }).
		Return(remote, nil, nil)
	mc.Origins.On("Get", mock.Anything, resourceID, newID).Return(remote, nil, nil)

	config := originConfig()
	config[protectionsvc.ProtectionOriginSchemaIP] = originNewIP

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "changing the ip of the only primary next to a backup updates it and follows the id from the api",
		Op:           support.OpApply,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    compositeID,
		CurrentState: originConfig(),
		NewConfig:    config,
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, fake *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)

			require.NotNil(t, sent)
			require.Equal(t, originNewIP, sent.IP)

			support.RequireStateID(t, state, fmt.Sprintf("%d:%d", resourceID, newID))
			support.RequireStateAttrs(t, state, map[string]string{protectionsvc.ProtectionOriginSchemaIP: originNewIP})
			fake.Origins.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything, mock.Anything)
			fake.Origins.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
		},
	}
}

func originUpdateAPIFailureCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Origins.On("Update", mock.Anything, resourceID, childID, mock.Anything).
		Return(nil, nil, fmt.Errorf("api error: mode is not allowed"))

	config := originConfig()
	config[protectionsvc.ProtectionOriginSchemaMode] = "down"

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "update surfaces the api error",
		Op:           support.OpApply,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    compositeID,
		CurrentState: originConfig(),
		NewConfig:    config,
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, fake *protectionmock.MockedProtection) {
			support.RequireOnlyErrorDiags(t, diags)
			support.RequireErrorDiagContains(t, diags, "mode is not allowed")
			support.RequireStateID(t, state, compositeID)
			fake.Origins.AssertNotCalled(t, "Get", mock.Anything, mock.Anything, mock.Anything)
		},
	}
}

func originDeleteCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Origins.On("Delete", mock.Anything, resourceID, childID).Return(nil, nil)

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "delete calls the api and clears the id",
		Op:           support.OpDelete,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    compositeID,
		CurrentState: originConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, fake *protectionmock.MockedProtection) {
			support.RequireNoDiags(t, diags)
			require.Nil(t, state)
			fake.Origins.AssertCalled(t, "Delete", mock.Anything, resourceID, childID)
		},
	}
}

func originDeleteAPIFailureCase() support.ResourceCase[*protectionmock.MockedProtection] {
	mc := protectionmock.NewMockedProtection()

	mc.Origins.On("Delete", mock.Anything, resourceID, childID).
		Return(nil, fmt.Errorf("api error: origin doesn't exist"))

	return support.ResourceCase[*protectionmock.MockedProtection]{
		Name:         "delete surfaces the api error and keeps the id in state",
		Op:           support.OpDelete,
		Prepare:      func() *protectionmock.MockedProtection { return mc },
		CurrentID:    compositeID,
		CurrentState: originConfig(),
		Check: func(t *testing.T, state *terraform.InstanceState, diags diag.Diagnostics, _ *protectionmock.MockedProtection) {
			support.RequireOnlyErrorDiags(t, diags)
			support.RequireErrorDiagContains(t, diags, "origin doesn't exist")
			support.RequireStateID(t, state, compositeID)
		},
	}
}

func TestIntegrationProtectionOrigin_TableDriven(t *testing.T) {
	t.Parallel()

	resource := protectionResource(t, protectionsvc.ProtectionOriginResource)

	cases := []support.ResourceCase[*protectionmock.MockedProtection]{
		originCreateCase(),
		originCreateZeroTuningCase(),
		originCreateUnsetTuningCase(),
		originCreateAPIFailureCase(),
		originCreateReadFailureCase(),
		originReadCase(),
		originReadAPIFailureCase(),
		originReadMalformedIDCase(),
		originUpdateCase(),
		originUpdateToZeroCase(),
		originReplaceOnIPChangeCase(),
		originUpdateIPInPlaceCase(),
		originUpdateAPIFailureCase(),
		originDeleteCase(),
		originDeleteAPIFailureCase(),
	}

	support.RunResourceCases(t, resource, cases, support.DispatchCaseWithRawConfig[*protectionmock.MockedProtection])
}

func planOriginIPChange(t *testing.T, resource *schema.Resource, mc *protectionmock.MockedProtection) (*terraform.InstanceDiff, error) {
	t.Helper()

	config := originConfig()
	config[protectionsvc.ProtectionOriginSchemaIP] = originNewIP

	return resource.Diff(
		t.Context(),
		support.NewState(t, resource, originConfig(), compositeID),
		terraform.NewResourceConfigRaw(config),
		mc.TestMeta(),
	)
}

func TestIntegrationProtectionOrigin_IPChangePlan(t *testing.T) {
	t.Parallel()

	resource := protectionResource(t, protectionsvc.ProtectionOriginResource)

	for name, tc := range map[string]struct {
		others   []protectionSDK.Origin
		replaced bool
	}{
		"the only origin": {
			replaced: true,
		},
		"next to another primary": {
			others:   []protectionSDK.Origin{otherOrigin("primary", originOtherIP)},
			replaced: true,
		},
		"to the address of a backup": {
			others:   []protectionSDK.Origin{otherOrigin("backup", originNewIP)},
			replaced: true,
		},
		"next to a backup": {
			others: []protectionSDK.Origin{otherOrigin("backup", originOtherIP)},
		},
		"next to a disabled origin": {
			others: []protectionSDK.Origin{otherOrigin("down", originOtherIP)},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			mc := protectionmock.NewMockedProtection()
			mc.Origins.On("List", mock.Anything, resourceID, mock.Anything).
				Return(append(tc.others, *originRemote()), nil, nil)

			diff, err := planOriginIPChange(t, resource, mc)
			require.NoError(t, err)
			require.Equal(t, tc.replaced, diff.RequiresNew())
		})
	}
}

func TestIntegrationProtectionOrigin_IPChangePlanReadsEveryPage(t *testing.T) {
	t.Parallel()

	const pageSize = 100

	page := make([]protectionSDK.Origin, pageSize)
	for i := range page {
		page[i] = protectionSDK.Origin{ID: int64(1000 + i), IP: fmt.Sprintf("198.51.100.%d", i), Mode: "backup"}
	}

	mc := protectionmock.NewMockedProtection()
	mc.Origins.On("List", mock.Anything, resourceID, &protectionSDK.OriginListOptions{Limit: pageSize}).
		Return(page, nil, nil)
	mc.Origins.On("List", mock.Anything, resourceID, &protectionSDK.OriginListOptions{Limit: pageSize, Offset: pageSize}).
		Return([]protectionSDK.Origin{otherOrigin("primary", originOtherIP), *originRemote()}, nil, nil)

	diff, err := planOriginIPChange(t, protectionResource(t, protectionsvc.ProtectionOriginResource), mc)
	require.NoError(t, err)
	require.True(t, diff.RequiresNew())
}

func TestIntegrationProtectionOrigin_IPChangePlanSurvivesChangesOfTheSameRun(t *testing.T) {
	t.Parallel()

	resource := protectionResource(t, protectionsvc.ProtectionOriginResource)

	for name, change := range map[string]func(*testing.T, *protectionmock.MockedProtection) diag.Diagnostics{
		"the backup is deleted": func(t *testing.T, mc *protectionmock.MockedProtection) diag.Diagnostics {
			t.Helper()
			mc.Origins.On("Delete", mock.Anything, resourceID, otherOriginID).Return(nil, nil)

			return resource.DeleteContext(t.Context(), otherOriginData(t, resource), mc.TestMeta())
		},
		"the backup is updated": func(t *testing.T, mc *protectionmock.MockedProtection) diag.Diagnostics {
			t.Helper()
			mc.Origins.On("Update", mock.Anything, resourceID, otherOriginID, mock.Anything).Return(originRemote(), nil, nil)
			mc.Origins.On("Get", mock.Anything, resourceID, otherOriginID).Return(originRemote(), nil, nil)

			return resource.UpdateContext(t.Context(), otherOriginData(t, resource), mc.TestMeta())
		},
		"another origin is created": func(t *testing.T, mc *protectionmock.MockedProtection) diag.Diagnostics {
			t.Helper()
			mc.Origins.On("Create", mock.Anything, resourceID, mock.Anything).Return(originRemote(), nil, nil)
			mc.Origins.On("Get", mock.Anything, resourceID, childID).Return(originRemote(), nil, nil)

			return resource.CreateContext(t.Context(), otherOriginData(t, resource), mc.TestMeta())
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			mc := protectionmock.NewMockedProtection()
			mc.Origins.On("List", mock.Anything, resourceID, mock.Anything).
				Return([]protectionSDK.Origin{*originRemote()}, nil, nil)

			support.RequireNoDiags(t, change(t, mc))

			diff, err := planOriginIPChange(t, resource, mc)
			require.NoError(t, err)
			require.False(t, diff.RequiresNew(), "an update planned in place must not turn into a replacement during apply")
		})
	}
}

func otherOriginData(t *testing.T, resource *schema.Resource) *schema.ResourceData {
	t.Helper()

	state := support.NewState(t, resource, originConfig(), fmt.Sprintf("%d:%d", resourceID, otherOriginID))
	state.RawConfig = support.NewRawConfig(t, resource, originConfig())

	return resource.Data(state)
}

func TestIntegrationProtectionOrigin_IPChangePlanReportsListFailure(t *testing.T) {
	t.Parallel()

	mc := protectionmock.NewMockedProtection()
	mc.Origins.On("List", mock.Anything, resourceID, mock.Anything).
		Return(nil, nil, fmt.Errorf("api error: server unavailable"))

	_, err := planOriginIPChange(t, protectionResource(t, protectionsvc.ProtectionOriginResource), mc)
	require.ErrorContains(t, err, "server unavailable")
}
