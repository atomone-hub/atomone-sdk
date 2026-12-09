package v1_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/gov/types"
	v1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
)

// The error text of Params.ValidateBasic can end up in state (a failed
// proposal's FailedReason), so it must be the same on every node.
func TestParamsValidateBasicErrorTextIsDeterministic(t *testing.T) {
	zero := time.Duration(0)

	testCases := []struct {
		name   string
		modify func(*v1.Params)
		expErr string
	}{
		{
			name:   "nil max deposit period",
			modify: func(p *v1.Params) { p.MaxDepositPeriod = nil },
			expErr: "maximum deposit period must not be nil",
		},
		{
			name:   "zero max deposit period",
			modify: func(p *v1.Params) { p.MaxDepositPeriod = &zero },
			expErr: "maximum deposit period must be positive: 0s",
		},
		{
			name:   "nil governor status change period",
			modify: func(p *v1.Params) { p.GovernorStatusChangePeriod = nil },
			expErr: "governor status change period must not be nil",
		},
		{
			name:   "zero governor status change period",
			modify: func(p *v1.Params) { p.GovernorStatusChangePeriod = &zero },
			expErr: "governor status change period must be positive: 0s",
		},
		{
			name:   "nil quorum range",
			modify: func(p *v1.Params) { p.QuorumRange = nil },
			expErr: "quorum range must not be nil",
		},
		{
			name:   "nil constitution amendment quorum range",
			modify: func(p *v1.Params) { p.ConstitutionAmendmentQuorumRange = nil },
			expErr: "constitution amendment quorum range must not be nil",
		},
		{
			name:   "nil law quorum range",
			modify: func(p *v1.Params) { p.LawQuorumRange = nil },
			expErr: "law quorum range must not be nil",
		},
		{
			name: "several invalid quorum ranges report the first in a fixed order",
			modify: func(p *v1.Params) {
				p.QuorumRange.Min = "10"
				p.QuorumRange.Max = "50"
				p.ConstitutionAmendmentQuorumRange.Min = "10"
				p.ConstitutionAmendmentQuorumRange.Max = "50"
				p.LawQuorumRange.Min = "10"
				p.LawQuorumRange.Max = "50"
			},
			expErr: "quorumRange.min too large: 10.000000000000000000",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// repeat to catch map iteration order or a printed address
			for range 50 {
				p := v1.DefaultParams()
				tc.modify(&p)
				require.EqualError(t, p.ValidateBasic(), tc.expErr)
			}
		})
	}
}

func TestMsgUpdateParamsValidateBasic(t *testing.T) {
	authority := authtypes.NewModuleAddress(types.ModuleName).String()
	zero := time.Duration(0)
	invalid := v1.DefaultParams()
	invalid.GovernorStatusChangePeriod = &zero

	require.NoError(t, (&v1.MsgUpdateParams{Authority: authority, Params: v1.DefaultParams()}).ValidateBasic())
	require.ErrorContains(t, (&v1.MsgUpdateParams{Authority: "invalid", Params: v1.DefaultParams()}).ValidateBasic(), "invalid authority address")
	require.EqualError(t, (&v1.MsgUpdateParams{Authority: authority, Params: invalid}).ValidateBasic(), "governor status change period must be positive: 0s")

	var _ sdk.HasValidateBasic = &v1.MsgUpdateParams{}
}
