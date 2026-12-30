package ante

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	govv1beta1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1beta1"
	cosmosante "github.com/cosmos/evm/ante/cosmos"
	"github.com/stretchr/testify/require"

	appminingtypes "github.com/UptickNetwork/uptick/x/appmining/types"
)

func TestDisabledAuthzMsgTypeURLsIncludesGovV1Beta1(t *testing.T) {
	urls := map[string]struct{}{}
	for _, u := range DisabledAuthzMsgTypeURLs() {
		urls[u] = struct{}{}
	}
	require.Contains(t, urls, sdk.MsgTypeURL(&govv1.MsgVote{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&govv1beta1.MsgVote{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&govv1beta1.MsgSubmitProposal{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&govv1beta1.MsgVoteWeighted{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&govv1beta1.MsgDeposit{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&govv1.MsgExecLegacyContent{}))
}

func TestAuthzLimiterRejectsGovV1Beta1VoteInMsgExec(t *testing.T) {
	voter := sdk.AccAddress([]byte("voter-address-bytes"))
	vote := govv1beta1.NewMsgVote(voter, 1, govv1beta1.OptionYes)
	exec := authz.NewMsgExec(voter, []sdk.Msg{vote})

	dec := cosmosante.NewAuthzLimiterDecorator(DisabledAuthzMsgTypeURLs()...)
	next := func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
		return ctx, nil
	}

	_, err := dec.AnteHandle(sdk.Context{}, &mockTxWithMsgs{msgs: []sdk.Msg{&exec}}, false, next)
	require.Error(t, err)
	require.Contains(t, err.Error(), sdk.MsgTypeURL(&govv1beta1.MsgVote{}))
}

func TestDisabledAuthzIncludesAppminingSensitiveMsgs(t *testing.T) {
	urls := map[string]struct{}{}
	for _, u := range DisabledAuthzMsgTypeURLs() {
		urls[u] = struct{}{}
	}
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgUpdateParams{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgGrantGasPayer{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgSetApplicationOwner{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgSubmitAttestation{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgChallengeAttestation{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgPause{}))
	// V1 entitlement control plane: authority-gated, never delegatable.
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgOpenEntitlementPool{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgFundEntitlementPool{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgSetEntitlementPoolPaused{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgRegisterRoleKey{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgSetRoleKeyStatus{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgRegisterAssessmentSigner{}))
	require.Contains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgSetAssessmentSignerStatus{}))
	// Permissionless surfaces stay grantable.
	require.NotContains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgFinalizeAttestation{}))
	require.NotContains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgFundRewardPool{}))
	// Wire-op messages are proof-keyed (signature over the record), not
	// signer-keyed: a grantee still needs the role key signature, so they stay
	// grantable -- same rule as the permissionless IBC surface.
	require.NotContains(t, urls, sdk.MsgTypeURL(&appminingtypes.MsgPublishCandidate{}))
}

func TestAuthzLimiterAllowsBankSendInMsgExec(t *testing.T) {
	from := sdk.AccAddress([]byte("from-address-bytes"))
	to := sdk.AccAddress([]byte("to-address-bytesxx"))
	send := banktypes.NewMsgSend(from, to, sdk.NewCoins(sdk.NewInt64Coin("auptick", 1)))
	exec := authz.NewMsgExec(from, []sdk.Msg{send})

	dec := cosmosante.NewAuthzLimiterDecorator(DisabledAuthzMsgTypeURLs()...)
	next := func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
		return ctx, nil
	}

	_, err := dec.AnteHandle(sdk.Context{}, &mockTxWithMsgs{msgs: []sdk.Msg{&exec}}, false, next)
	require.NoError(t, err)
}
