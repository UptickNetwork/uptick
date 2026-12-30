// Package v052 implements the v0.5.2 upgrade plan.
//
// Both public chains last completed `v0.5.1`. This handler:
//
//  1. Refuses a pre-v0.4.0 ethermint starting state.
//  2. Runs module migrations, which advances origin x/appmining from
//     ConsensusVersion 1 to 2 (Migrate1to2) and is a no-op on mainnet (already 2).
//  3. Clears the ICA host allow-list to an empty set while leaving the host
//     enabled, as defense in depth after the cosmos/evm ante-verification fix.
//  4. Repairs x/gov expedited-proposal params left on SDK defaults: both public
//     chains still store expedited_min_deposit as 50000000stake, and origin's
//     expedited_voting_period equals its 86400s voting_period.
//
// It does not rewrite live appmining params: origin's 600s challenge window,
// mainnet's 86400s window, and stored timing zeros stay as they are.
// Migrate1to2 re-pauses the four legacy flows; origin currently has challenge
// and settlement unpaused, so that pause decision must be confirmed before the
// plan is scheduled.
package v052

import (
	"context"
	"fmt"

	storetypes "cosmossdk.io/store/types"
	upgradetypes "cosmossdk.io/x/upgrade/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	evmtypes "github.com/cosmos/evm/x/vm/types"
	icahosttypes "github.com/cosmos/ibc-go/v10/modules/apps/27-interchain-accounts/host/types"

	"github.com/UptickNetwork/uptick/app/upgrades"
)

const upgradeName = "v0.5.2"

// migrationsAppliedKey records that this handler completed, so a replayed plan
// skips the custom steps and only re-runs RunMigrations.
var migrationsAppliedKey = []byte("v0.5.2/migrations-applied")

// Upgrade is the v0.5.2 upgrade plan. No store is added or deleted.
var Upgrade = upgrades.Upgrade{
	UpgradeName:               upgradeName,
	UpgradeHandlerConstructor: upgradeHandlerConstructor,
	StoreUpgrades:             &storetypes.StoreUpgrades{},
}

func upgradeHandlerConstructor(
	_ *module.Manager,
	c module.Configurator,
	box upgrades.Toolbox,
) upgradetypes.UpgradeHandler {
	return func(ctx context.Context, _ upgradetypes.Plan, vm module.VersionMap) (module.VersionMap, error) {
		sdkCtx := sdk.UnwrapSDKContext(ctx)
		logger := sdkCtx.Logger()

		storeKey := box.GetKVStoreKey(upgradetypes.StoreKey)
		if storeKey == nil {
			return nil, fmt.Errorf("x/upgrade store key is not registered")
		}
		upgradeStore := sdkCtx.KVStore(storeKey)

		if upgradeStore.Has(migrationsAppliedKey) {
			logger.Info("v0.5.2 migration set already applied; re-running module migrations only",
				"upgrade", upgradeName)
			return box.ModuleManager.RunMigrations(sdkCtx, c, vm)
		}

		if !evmCoinInfoPresent(sdkCtx, box.GetKVStoreKey(evmtypes.StoreKey)) {
			return nil, fmt.Errorf(
				"v0.5.2 refuses a legacy ethermint starting state: EvmCoinInfo is absent; " +
					"both public chains must already have completed v0.5.1",
			)
		}

		logger.Info("executing upgrade plan",
			"name", upgradeName,
			"change", "module migrations + ICA host allow-list cleared + expedited gov params repaired",
		)

		newVM, err := box.ModuleManager.RunMigrations(sdkCtx, c, vm)
		if err != nil {
			return nil, fmt.Errorf("run migrations: %w", err)
		}

		// Changing keeper authority does not rewrite the live ICA host params.
		// Empty allow-list keeps the host enabled for channel handshake but
		// rejects ICA-dispatched messages, including MsgExec / MsgEthereumTx.
		box.ICAHostKeeper.SetParams(sdkCtx, icahosttypes.NewParams(true, []string{}))

		if err := repairExpeditedGovParams(sdkCtx, box); err != nil {
			return nil, fmt.Errorf("repair expedited gov params: %w", err)
		}

		upgradeStore.Set(migrationsAppliedKey, []byte{0x01})
		logger.Info("v0.5.2 migration set complete", "upgrade", upgradeName)
		return newVM, nil
	}
}

func evmCoinInfoPresent(ctx sdk.Context, evmStoreKey *storetypes.KVStoreKey) bool {
	if evmStoreKey == nil {
		return false
	}
	return ctx.KVStore(evmStoreKey).Has(evmtypes.KeyPrefixEvmCoinInfo)
}
