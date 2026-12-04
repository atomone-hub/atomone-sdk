package types

import (
	storetypes "cosmossdk.io/store/types"
)

type anteFailedBlockGasMeterKey struct{}

// WithAnteFailedBlockGasMeter returns a context carrying the meter that
// accumulates, during FinalizeBlock, the block gas charged to transactions whose
// ante handler did not complete. Such transactions pay no fee: the ante handler
// writes, including the fee deduction, are discarded.
func (c Context) WithAnteFailedBlockGasMeter(meter storetypes.GasMeter) Context {
	return c.WithValue(anteFailedBlockGasMeterKey{}, meter)
}

// AnteFailedBlockGasMeter returns the meter set by WithAnteFailedBlockGasMeter,
// or nil outside of FinalizeBlock.
func (c Context) AnteFailedBlockGasMeter() storetypes.GasMeter {
	meter, _ := c.Value(anteFailedBlockGasMeterKey{}).(storetypes.GasMeter)
	return meter
}
