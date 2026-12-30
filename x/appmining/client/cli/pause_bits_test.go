package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParsePauseBits_AcceptsEntitlement(t *testing.T) {
	bits, err := parsePauseBits("entitlement")
	require.NoError(t, err)
	require.True(t, bits.EntitlementPaused)
	require.False(t, bits.AttestationPaused)
}

func TestParsePauseBits_AcceptsMixedBits(t *testing.T) {
	bits, err := parsePauseBits("challenge, entitlement")
	require.NoError(t, err)
	require.True(t, bits.ChallengePaused)
	require.True(t, bits.EntitlementPaused)
}

func TestParsePauseBits_RejectsUnknown(t *testing.T) {
	_, err := parsePauseBits("v1")
	require.Error(t, err)
}
