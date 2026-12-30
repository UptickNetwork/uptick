package app

import (
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	upgradetypes "cosmossdk.io/x/upgrade/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	evmtypes "github.com/cosmos/evm/x/vm/types"
	icahosttypes "github.com/cosmos/ibc-go/v10/modules/apps/27-interchain-accounts/host/types"
	"github.com/stretchr/testify/require"

	v052 "github.com/UptickNetwork/uptick/app/upgrades/v052"
	appminingtypes "github.com/UptickNetwork/uptick/x/appmining/types"
)

func v052Plan() upgradetypes.Plan {
	return upgradetypes.Plan{Name: v052.Upgrade.UpgradeName, Height: 200}
}

const migrationsAppliedV052Key = "v0.5.2/migrations-applied"

func restoreV052SharedState(t *testing.T, app *Uptick, ctx sdk.Context) {
	t.Helper()
	restoreSharedState(t, app)

	icaHostParams := app.ICAHostKeeper.GetParams(ctx)
	appminingParams := app.AppminingKeeper.GetParams(ctx)
	govParams, err := app.GovKeeper.Params.Get(ctx)
	require.NoError(t, err)
	t.Cleanup(func() {
		app.ICAHostKeeper.SetParams(sharedTestAppCtx, icaHostParams)
		require.NoError(t, app.AppminingKeeper.SetParams(sharedTestAppCtx, appminingParams))
		require.NoError(t, app.GovKeeper.Params.Set(sharedTestAppCtx, govParams))
	})
}

func seedLiveBrokenExpeditedGovParams(t *testing.T, app *Uptick, ctx sdk.Context, denom string, voting, expedited time.Duration) {
	t.Helper()

	params, err := app.GovKeeper.Params.Get(ctx)
	require.NoError(t, err)

	minAmount := sdkmath.NewInt(1000).MulRaw(1_000_000_000_000_000_000)
	params.MinDeposit = sdk.NewCoins(sdk.NewCoin(denom, minAmount))
	params.ExpeditedMinDeposit = sdk.NewCoins(sdk.NewInt64Coin("stake", 50_000_000))
	params.VotingPeriod = durationPtr(voting)
	params.ExpeditedVotingPeriod = durationPtr(expedited)
	require.NoError(t, app.GovKeeper.Params.Set(ctx, params))
}

func durationPtr(d time.Duration) *time.Duration {
	return &d
}

func requireRepairedExpeditedGovParams(t *testing.T, app *Uptick, ctx sdk.Context, denom string, wantExpedited time.Duration) {
	t.Helper()

	params, err := app.GovKeeper.Params.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewCoin(denom, sdkmath.NewInt(5000).MulRaw(1_000_000_000_000_000_000))), sdk.NewCoins(params.ExpeditedMinDeposit...))
	require.NotNil(t, params.ExpeditedVotingPeriod)
	require.Equal(t, wantExpedited, *params.ExpeditedVotingPeriod)
	require.NoError(t, params.ValidateBasic())
}

// TestV052UpgradeHandlerMigratesAppminingAndClearsICAHost covers the origin
// starting state: appmining still at ConsensusVersion 1, challenge/settlement
// unpaused, ICA host allow-list open, expedited gov params on SDK defaults.
// The handler must run Migrate1to2, keep the live challenge window, empty the
// ICA allow-list, and repair the expedited params.
func TestV052UpgradeHandlerMigratesAppminingAndClearsICAHost(t *testing.T) {
	app, ctx := sharedTestApp(t)
	restoreV052SharedState(t, app, ctx)

	require.True(t, ctx.KVStore(app.GetKey(evmtypes.StoreKey)).Has(evmtypes.KeyPrefixEvmCoinInfo),
		"shared app must carry EvmCoinInfo or the handler refuses the upgrade")

	upgradeStore := ctx.KVStore(app.GetKey(upgradetypes.StoreKey))
	require.False(t, upgradeStore.Has([]byte(migrationsAppliedV052Key)))
	t.Cleanup(func() {
		upgradeStore.Delete([]byte(migrationsAppliedV052Key))
	})

	params := app.AppminingKeeper.GetParams(ctx)
	if params.PauseState == nil {
		params.PauseState = &appminingtypes.PauseState{}
	}
	params.PauseState.AttestationPaused = true
	params.PauseState.GasCreditPaused = true
	params.PauseState.ChallengePaused = false
	params.PauseState.SettlementPaused = false
	params.ChallengeWindowSeconds = 600
	require.NoError(t, app.AppminingKeeper.SetParams(ctx, params))

	app.ICAHostKeeper.SetParams(ctx, icahosttypes.NewParams(true, []string{"*"}))
	seedLiveBrokenExpeditedGovParams(t, app, ctx, "auoc", 24*time.Hour, 24*time.Hour)

	vm := app.mm.GetVersionMap()
	vm[appminingtypes.ModuleName] = 1

	handler := v052.Upgrade.UpgradeHandlerConstructor(app.mm, app.configurator, app.toolbox())
	newVM, err := handler(ctx, v052Plan(), vm)
	require.NoError(t, err)
	require.Equal(t, uint64(2), newVM[appminingtypes.ModuleName],
		"origin appmining must advance from ConsensusVersion 1 to 2")

	require.True(t, upgradeStore.Has([]byte(migrationsAppliedV052Key)))

	after := app.AppminingKeeper.GetParams(ctx)
	require.Equal(t, uint64(600), after.ChallengeWindowSeconds,
		"upgrade must not overwrite a chain's live challenge window")
	require.NotNil(t, after.PauseState)
	require.True(t, after.PauseState.AttestationPaused)
	require.True(t, after.PauseState.ChallengePaused,
		"Migrate1to2 re-pauses the legacy challenge flow")
	require.True(t, after.PauseState.SettlementPaused,
		"Migrate1to2 re-pauses the legacy settlement flow")
	require.True(t, after.PauseState.GasCreditPaused)

	ica := app.ICAHostKeeper.GetParams(ctx)
	require.True(t, ica.HostEnabled)
	require.Empty(t, ica.AllowMessages)
	requireRepairedExpeditedGovParams(t, app, ctx, "auoc", 12*time.Hour)

	_, err = handler(ctx, v052Plan(), newVM)
	require.NoError(t, err)
	require.Equal(t, uint64(600), app.AppminingKeeper.GetParams(ctx).ChallengeWindowSeconds)
	require.Empty(t, app.ICAHostKeeper.GetParams(ctx).AllowMessages)
	requireRepairedExpeditedGovParams(t, app, ctx, "auoc", 12*time.Hour)
}

// TestV052UpgradeHandlerIsNoopForAppminingCV2 covers mainnet: appmining is
// already at ConsensusVersion 2, so RunMigrations must leave the module
// version unchanged.
func TestV052UpgradeHandlerIsNoopForAppminingCV2(t *testing.T) {
	app, ctx := sharedTestApp(t)
	restoreV052SharedState(t, app, ctx)

	upgradeStore := ctx.KVStore(app.GetKey(upgradetypes.StoreKey))
	t.Cleanup(func() {
		upgradeStore.Delete([]byte(migrationsAppliedV052Key))
	})

	seedLiveBrokenExpeditedGovParams(t, app, ctx, "auptick", 48*time.Hour, 24*time.Hour)

	vm := app.mm.GetVersionMap()
	require.Equal(t, uint64(2), vm[appminingtypes.ModuleName])

	handler := v052.Upgrade.UpgradeHandlerConstructor(app.mm, app.configurator, app.toolbox())
	newVM, err := handler(ctx, v052Plan(), vm)
	require.NoError(t, err)
	require.Equal(t, uint64(2), newVM[appminingtypes.ModuleName])
	requireRepairedExpeditedGovParams(t, app, ctx, "auptick", 24*time.Hour)
}

// TestV052UpgradeHandlerLeavesValidExpeditedGovParams covers a chain whose
// expedited deposit already uses the chain denom and whose expedited voting
// period is already shorter than the regular period.
func TestV052UpgradeHandlerLeavesValidExpeditedGovParams(t *testing.T) {
	app, ctx := sharedTestApp(t)
	restoreV052SharedState(t, app, ctx)

	upgradeStore := ctx.KVStore(app.GetKey(upgradetypes.StoreKey))
	t.Cleanup(func() {
		upgradeStore.Delete([]byte(migrationsAppliedV052Key))
	})

	params, err := app.GovKeeper.Params.Get(ctx)
	require.NoError(t, err)
	minAmount := sdkmath.NewInt(1000).MulRaw(1_000_000_000_000_000_000)
	customExpedited := sdkmath.NewInt(2000).MulRaw(1_000_000_000_000_000_000)
	voting := 48 * time.Hour
	expedited := 24 * time.Hour
	params.MinDeposit = sdk.NewCoins(sdk.NewCoin("auptick", minAmount))
	params.ExpeditedMinDeposit = sdk.NewCoins(sdk.NewCoin("auptick", customExpedited))
	params.VotingPeriod = durationPtr(voting)
	params.ExpeditedVotingPeriod = durationPtr(expedited)
	require.NoError(t, params.ValidateBasic())
	require.NoError(t, app.GovKeeper.Params.Set(ctx, params))

	handler := v052.Upgrade.UpgradeHandlerConstructor(app.mm, app.configurator, app.toolbox())
	_, err = handler(ctx, v052Plan(), app.mm.GetVersionMap())
	require.NoError(t, err)

	after, err := app.GovKeeper.Params.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewCoin("auptick", customExpedited)), sdk.NewCoins(after.ExpeditedMinDeposit...))
	require.Equal(t, expedited, *after.ExpeditedVotingPeriod)
}
