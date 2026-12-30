package v052

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUpgradeMetadata(t *testing.T) {
	t.Parallel()
	require.Equal(t, "v0.5.2", Upgrade.UpgradeName)
	require.NotNil(t, Upgrade.StoreUpgrades)
	require.Empty(t, Upgrade.StoreUpgrades.Added)
	require.Empty(t, Upgrade.StoreUpgrades.Deleted)
	require.NotNil(t, Upgrade.UpgradeHandlerConstructor)
}
