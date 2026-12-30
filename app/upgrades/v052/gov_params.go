package v052

import (
	"fmt"
	"time"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"

	"github.com/UptickNetwork/uptick/app/upgrades"
)

// repairExpeditedGovParams rewrites the live x/gov expedited-proposal fields
// that SDK migrations left on Cosmos defaults.
//
// Both public chains currently store expedited_min_deposit as 50000000stake,
// while deposits are only accepted in the chain denom listed in min_deposit.
// Origin also stores expedited_voting_period equal to voting_period, which
// fails Params.ValidateBasic and would block a later MsgUpdateParams.
//
// The repair is idempotent: already-valid expedited params are left unchanged.
func repairExpeditedGovParams(ctx sdk.Context, box upgrades.Toolbox) error {
	if box.GovKeeper == nil {
		return fmt.Errorf("gov keeper is not registered")
	}

	params, err := box.GovKeeper.Params.Get(ctx)
	if err != nil {
		return fmt.Errorf("read gov params: %w", err)
	}

	changed, err := applyExpeditedGovParamRepair(&params)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}

	if err := params.ValidateBasic(); err != nil {
		return fmt.Errorf("repaired gov params invalid: %w", err)
	}
	if err := box.GovKeeper.Params.Set(ctx, params); err != nil {
		return fmt.Errorf("write gov params: %w", err)
	}

	ctx.Logger().Info("repaired expedited governance params",
		"upgrade", upgradeName,
		"expedited_min_deposit", sdk.NewCoins(params.ExpeditedMinDeposit...).String(),
		"expedited_voting_period", params.ExpeditedVotingPeriod.String(),
	)
	return nil
}

// applyExpeditedGovParamRepair mutates params in place and reports whether any
// field changed. It does not write the store.
func applyExpeditedGovParamRepair(params *govv1.Params) (bool, error) {
	if params == nil {
		return false, fmt.Errorf("gov params are nil")
	}

	minDeposit := sdk.NewCoins(params.MinDeposit...)
	if minDeposit.Empty() || !minDeposit.IsValid() {
		return false, fmt.Errorf("gov min_deposit is empty or invalid: %s", minDeposit)
	}

	changed := false
	if expeditedMinDepositNeedsRepair(minDeposit, sdk.NewCoins(params.ExpeditedMinDeposit...)) {
		params.ExpeditedMinDeposit = expeditedMinDepositFrom(minDeposit)
		changed = true
	}

	periodChanged, err := repairExpeditedVotingPeriod(params)
	if err != nil {
		return false, err
	}
	return changed || periodChanged, nil
}

func expeditedMinDepositNeedsRepair(minDeposit, expedited sdk.Coins) bool {
	if expedited.Empty() || !expedited.IsValid() {
		return true
	}

	accepted := make(map[string]struct{}, len(minDeposit))
	for _, coin := range minDeposit {
		accepted[coin.Denom] = struct{}{}
	}
	for _, coin := range expedited {
		if _, ok := accepted[coin.Denom]; !ok {
			return true
		}
	}

	// Same denoms, but ValidateBasic requires the expedited amount to be
	// strictly greater than the regular minimum.
	return expedited.IsAllLTE(minDeposit)
}

func expeditedMinDepositFrom(minDeposit sdk.Coins) sdk.Coins {
	ratio := sdkmath.NewInt(govv1.DefaultMinExpeditedDepositTokensRatio)
	out := make(sdk.Coins, 0, len(minDeposit))
	for _, coin := range minDeposit {
		out = append(out, sdk.NewCoin(coin.Denom, coin.Amount.Mul(ratio)))
	}
	return out
}

func repairExpeditedVotingPeriod(params *govv1.Params) (bool, error) {
	if params.VotingPeriod == nil || params.VotingPeriod.Seconds() <= 0 {
		return false, fmt.Errorf("gov voting_period must be positive")
	}

	needsRepair := params.ExpeditedVotingPeriod == nil ||
		params.ExpeditedVotingPeriod.Seconds() >= params.VotingPeriod.Seconds()
	if !needsRepair {
		return false, nil
	}

	half := *params.VotingPeriod / 2
	if half <= 0 {
		return false, fmt.Errorf(
			"cannot derive an expedited voting period strictly less than voting_period %s",
			params.VotingPeriod,
		)
	}
	params.ExpeditedVotingPeriod = durationPtr(half)
	return true, nil
}

func durationPtr(d time.Duration) *time.Duration {
	return &d
}
