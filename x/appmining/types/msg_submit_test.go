package types_test

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/UptickNetwork/uptick/x/appmining/types"
)

func sampleSubmitAttestation(submitter string) types.AttestationCommitment {
	appID := make([]byte, 32)
	appID[0] = 0x11
	hash := make([]byte, 32)
	hash[0] = 0x22
	return types.AttestationCommitment{
		AppId:              appID,
		Epoch:              1,
		Profile:            types.DefaultUGEProfile,
		ProfileVersion:     types.DefaultUGEProfileVersion,
		AttestationHash:    hash,
		EvidenceRoot:       hash,
		ResultCommitment:   hash,
		RewardRequested:    "10",
		GasCreditRequested: "0",
		Submitter:          submitter,
	}
}

func TestMsgSubmitAttestation_EmptyNestedSubmitterInheritsSigner(t *testing.T) {
	signer := sdk.AccAddress(make([]byte, 20)).String()
	msg := &types.MsgSubmitAttestation{
		Submitter:   signer,
		Attestation: sampleSubmitAttestation(""),
	}
	require.NoError(t, msg.ValidateBasic())
}

func TestMsgSubmitAttestation_MismatchedNestedSubmitterRejected(t *testing.T) {
	signer := sdk.AccAddress(make([]byte, 20)).String()
	otherBz := make([]byte, 20)
	otherBz[0] = 0x01
	other := sdk.AccAddress(otherBz).String()
	msg := &types.MsgSubmitAttestation{
		Submitter:   signer,
		Attestation: sampleSubmitAttestation(other),
	}
	require.Error(t, msg.ValidateBasic())
}
