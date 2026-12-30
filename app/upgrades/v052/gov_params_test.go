package v052

import (
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/stretchr/testify/require"
)

func TestApplyExpeditedGovParamRepair(t *testing.T) {
	t.Parallel()

	minDeposit := sdk.NewCoins(sdk.NewCoin("auptick", sdkmath.NewInt(1000).MulRaw(1_000_000_000_000_000_000)))
	voting := 48 * time.Hour
	expeditedOK := 24 * time.Hour
	day := 24 * time.Hour

	t.Run("mainnet leftover stake deposit", func(t *testing.T) {
		t.Parallel()
		params := govv1.DefaultParams()
		params.MinDeposit = minDeposit
		params.ExpeditedMinDeposit = sdk.NewCoins(sdk.NewInt64Coin("stake", 50_000_000))
		params.VotingPeriod = durationPtr(voting)
		params.ExpeditedVotingPeriod = durationPtr(expeditedOK)

		changed, err := applyExpeditedGovParamRepair(&params)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, sdk.NewCoins(sdk.NewCoin("auptick", sdkmath.NewInt(5000).MulRaw(1_000_000_000_000_000_000))), sdk.NewCoins(params.ExpeditedMinDeposit...))
		require.Equal(t, expeditedOK, *params.ExpeditedVotingPeriod)
		require.NoError(t, params.ValidateBasic())
	})

	t.Run("origin equal voting periods", func(t *testing.T) {
		t.Parallel()
		params := govv1.DefaultParams()
		params.MinDeposit = sdk.NewCoins(sdk.NewCoin("auoc", sdkmath.NewInt(1000).MulRaw(1_000_000_000_000_000_000)))
		params.ExpeditedMinDeposit = sdk.NewCoins(sdk.NewInt64Coin("stake", 50_000_000))
		params.VotingPeriod = durationPtr(day)
		params.ExpeditedVotingPeriod = durationPtr(day)

		changed, err := applyExpeditedGovParamRepair(&params)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, sdk.NewCoins(sdk.NewCoin("auoc", sdkmath.NewInt(5000).MulRaw(1_000_000_000_000_000_000))), sdk.NewCoins(params.ExpeditedMinDeposit...))
		require.Equal(t, 12*time.Hour, *params.ExpeditedVotingPeriod)
		require.NoError(t, params.ValidateBasic())
	})

	t.Run("already valid params stay put", func(t *testing.T) {
		t.Parallel()
		params := govv1.DefaultParams()
		params.MinDeposit = minDeposit
		params.ExpeditedMinDeposit = sdk.NewCoins(sdk.NewCoin("auptick", sdkmath.NewInt(2000).MulRaw(1_000_000_000_000_000_000)))
		params.VotingPeriod = durationPtr(voting)
		params.ExpeditedVotingPeriod = durationPtr(expeditedOK)

		beforeDeposit := sdk.NewCoins(params.ExpeditedMinDeposit...)
		changed, err := applyExpeditedGovParamRepair(&params)
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, beforeDeposit, sdk.NewCoins(params.ExpeditedMinDeposit...))
		require.Equal(t, expeditedOK, *params.ExpeditedVotingPeriod)
	})

	t.Run("same denom but not greater than min deposit", func(t *testing.T) {
		t.Parallel()
		params := govv1.DefaultParams()
		params.MinDeposit = minDeposit
		params.ExpeditedMinDeposit = sdk.NewCoins(sdk.NewInt64Coin("auptick", 50_000_000))
		params.VotingPeriod = durationPtr(voting)
		params.ExpeditedVotingPeriod = durationPtr(expeditedOK)

		changed, err := applyExpeditedGovParamRepair(&params)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, sdk.NewCoins(sdk.NewCoin("auptick", sdkmath.NewInt(5000).MulRaw(1_000_000_000_000_000_000))), sdk.NewCoins(params.ExpeditedMinDeposit...))
	})

	t.Run("repair is idempotent", func(t *testing.T) {
		t.Parallel()
		params := govv1.DefaultParams()
		params.MinDeposit = minDeposit
		params.ExpeditedMinDeposit = sdk.NewCoins(sdk.NewInt64Coin("stake", 50_000_000))
		params.VotingPeriod = durationPtr(day)
		params.ExpeditedVotingPeriod = durationPtr(day)

		changed, err := applyExpeditedGovParamRepair(&params)
		require.NoError(t, err)
		require.True(t, changed)

		changed, err = applyExpeditedGovParamRepair(&params)
		require.NoError(t, err)
		require.False(t, changed)
		require.NoError(t, params.ValidateBasic())
	})
}
