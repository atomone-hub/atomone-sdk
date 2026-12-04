package baseapp_test

import (
	"context"
	"strconv"
	"testing"

	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/stretchr/testify/require"

	errorsmod "cosmossdk.io/errors"
	storetypes "cosmossdk.io/store/types"

	"github.com/cosmos/cosmos-sdk/baseapp"
	baseapptestutil "github.com/cosmos/cosmos-sdk/baseapp/testutil"
	"github.com/cosmos/cosmos-sdk/testutil/testdata"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
)

// counterServerGasThenFail consumes msg.Counter gas, then fails if the message
// asks for it.
type counterServerGasThenFail struct{}

func (counterServerGasThenFail) IncrementCounter(ctx context.Context, msg *baseapptestutil.MsgCounter) (*baseapptestutil.MsgCreateCounterResponse, error) {
	sdk.UnwrapSDKContext(ctx).GasMeter().ConsumeGas(uint64(msg.Counter), "test")
	if msg.FailOnHandler {
		return nil, errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "message handler failure")
	}
	return &baseapptestutil.MsgCreateCounterResponse{}, nil
}

// TestABCI_AnteFailedBlockGasMeter checks that FinalizeBlock records in the
// ante-failed block gas meter the block gas of transactions whose ante handler
// failed, and only theirs: transactions whose messages fail after the ante
// handler completed have paid their fee.
func TestABCI_AnteFailedBlockGasMeter(t *testing.T) {
	var blockGas, anteFailedGas uint64

	opts := []func(*baseapp.BaseApp){
		func(bapp *baseapp.BaseApp) {
			bapp.SetAnteHandler(func(ctx sdk.Context, tx sdk.Tx, simulate bool) (sdk.Context, error) {
				newCtx := ctx.WithGasMeter(storetypes.NewGasMeter(1000))
				counter, failOnAnte := parseTxMemo(t, tx)
				newCtx.GasMeter().ConsumeGas(uint64(counter), "counter-ante")
				if failOnAnte {
					return newCtx, errorsmod.Wrap(sdkerrors.ErrUnauthorized, "ante handler failure")
				}
				return newCtx, nil
			})
		},
		func(bapp *baseapp.BaseApp) {
			bapp.SetEndBlocker(func(ctx sdk.Context) (sdk.EndBlock, error) {
				blockGas = ctx.BlockGasMeter().GasConsumed()
				anteFailedGas = ctx.AnteFailedBlockGasMeter().GasConsumed()
				return sdk.EndBlock{}, nil
			})
		},
	}

	suite := NewBaseAppSuite(t, opts...)
	baseapptestutil.RegisterCounterServer(suite.baseApp.MsgServiceRouter(), counterServerGasThenFail{})

	_, err := suite.baseApp.InitChain(&abci.RequestInitChain{
		ConsensusParams: &cmtproto.ConsensusParams{Block: &cmtproto.BlockParams{MaxGas: 10000}},
	})
	require.NoError(t, err)

	newTx := func(anteGas, msgGas int64, failOnAnte, failOnHandler bool) []byte {
		_, _, addr := testdata.KeyTestPubAddr()
		builder := suite.txConfig.NewTxBuilder()
		require.NoError(t, builder.SetMsgs(&baseapptestutil.MsgCounter{Counter: msgGas, FailOnHandler: failOnHandler, Signer: addr.String()}))
		builder.SetMemo("counter=" + strconv.FormatInt(anteGas, 10) + "&failOnAnte=" + strconv.FormatBool(failOnAnte))
		setTxSignature(t, builder, uint64(anteGas))
		bz, err := suite.txConfig.TxEncoder()(builder.GetTx())
		require.NoError(t, err)
		return bz
	}

	res, err := suite.baseApp.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: suite.baseApp.LastBlockHeight() + 1,
		Txs: [][]byte{
			newTx(5, 3, false, false), // succeeds
			newTx(7, 0, true, false),  // fails in the ante handler: paid nothing
			newTx(4, 2, false, true),  // fails in its message: paid its fee
		},
	})
	require.NoError(t, err)
	require.Len(t, res.TxResults, 3)
	require.True(t, res.TxResults[0].IsOK())
	require.False(t, res.TxResults[1].IsOK())
	require.False(t, res.TxResults[2].IsOK())

	require.Equal(t, uint64(5+3+7+4+2), blockGas)
	require.Equal(t, uint64(7), anteFailedGas)
}
