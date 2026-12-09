package keeper

import (
	"context"
	"fmt"
	"slices"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttypes "github.com/cometbft/cometbft/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/event"
	storetypes "cosmossdk.io/core/store"
	"cosmossdk.io/errors"

	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/consensus/exported"
	"github.com/cosmos/cosmos-sdk/x/consensus/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
)

var StoreKey = "Consensus"

// MinBlockMaxGas is the smallest Block.MaxGas, other than -1 (unlimited), that
// UpdateParams accepts.
const MinBlockMaxGas int64 = 1_000_000

type Keeper struct {
	storeService storetypes.KVStoreService
	event        event.Service

	authority   string
	ParamsStore collections.Item[cmtproto.ConsensusParams]
}

var _ exported.ConsensusParamSetter = Keeper{}.ParamsStore

func NewKeeper(cdc codec.BinaryCodec, storeService storetypes.KVStoreService, authority string, em event.Service) Keeper {
	sb := collections.NewSchemaBuilder(storeService)
	return Keeper{
		storeService: storeService,
		authority:    authority,
		event:        em,
		ParamsStore:  collections.NewItem(sb, collections.NewPrefix("Consensus"), "params", codec.CollValue[cmtproto.ConsensusParams](cdc)),
	}
}

func (k *Keeper) GetAuthority() string {
	return k.authority
}

// Querier

var _ types.QueryServer = Keeper{}

// Params queries params of consensus module
func (k Keeper) Params(ctx context.Context, _ *types.QueryParamsRequest) (*types.QueryParamsResponse, error) {
	params, err := k.ParamsStore.Get(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &types.QueryParamsResponse{Params: &params}, nil
}

// MsgServer

var _ types.MsgServer = Keeper{}

func (k Keeper) UpdateParams(ctx context.Context, msg *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if k.GetAuthority() != msg.Authority {
		return nil, errors.Wrapf(govtypes.ErrInvalidSigner, "invalid authority; expected %s, got %s", k.GetAuthority(), msg.Authority)
	}

	consensusParams, err := msg.ToProtoConsensusParams()
	if err != nil {
		return nil, err
	}

	paramsProto, err := k.ParamsStore.Get(ctx)
	if err != nil {
		return nil, err
	}

	// initialize version params with zero value if not set
	if paramsProto.Version == nil {
		paramsProto.Version = &cmtproto.VersionParams{}
	}

	params := cmttypes.ConsensusParamsFromProto(paramsProto)

	nextParams := params.Update(&consensusParams)

	// NOTE: do not override the version params
	// consensusParams.Version always has DefaultConsensusParams version: 0
	// AppVersion is updated by x/upgrade during migrations
	nextParams.Version = params.Version
	if err := nextParams.ValidateBasic(); err != nil {
		return nil, err
	}

	// SECURITY: Block.MaxBytes must hold a block's header, the last commit of
	// the largest validator set CometBFT accepts and the evidence. CometBFT's
	// ValidateBasic only rejects 0, values below -1 and values above
	// MaxBlockSizeBytes, but a smaller limit makes MaxDataBytesNoEvidence panic
	// when the block that stores it is committed, and again on every restart
	// as the node replays that block. The commit is sized for the largest
	// validator set the staking MaxValidators param allows, so that a later
	// increase of the validator set cannot reach the panic either. CometBFT's
	// MaxVotesCount is not used: at its MaxSignatureSize, sized for ML-DSA-65,
	// that commit alone exceeds the default Block.MaxBytes.
	if nextParams.Block.MaxBytes != -1 {
		minMaxBytes := cmttypes.MaxOverheadForBlock + cmttypes.MaxHeaderBytes +
			cmttypes.MaxCommitBytes(int(stakingtypes.MaxMaxValidators)) + nextParams.Evidence.MaxBytes
		if nextParams.Block.MaxBytes < minMaxBytes {
			return nil, fmt.Errorf("Block.MaxBytes %d is below %d, the size of a block header, commit and evidence; use -1 for the maximum or a larger limit", nextParams.Block.MaxBytes, minMaxBytes)
		}
	}

	// SECURITY: Block.MaxGas must leave room for ordinary transactions.
	// CometBFT's ValidateBasic only rejects values below -1, but the ante
	// handler refuses every transaction whose gas limit exceeds Block.MaxGas and
	// CometBFT's mempool enforces 0 as a block gas budget of zero. A budget
	// below the gas of a transaction refuses all of them, including the votes
	// on a proposal that would repair the parameter.
	if nextParams.Block.MaxGas != -1 && nextParams.Block.MaxGas < MinBlockMaxGas {
		return nil, fmt.Errorf("Block.MaxGas %d is below %d; use -1 for unlimited or a larger limit", nextParams.Block.MaxGas, MinBlockMaxGas)
	}

	// SECURITY: Validator.PubKeyTypes may only be extended, never shrunk.
	// CometBFT's ValidateBasic only checks that the list is non-empty and
	// contains known types, so an update that drops a currently allowed type
	// (e.g. ["ed25519"] -> ["secp256k1"]) passes every existing check but is
	// later rejected by CometBFT's validateValidatorUpdates for the active
	// validators, which panics in applyBlock and halts the whole chain
	// irrecoverably. Keep every type the current validators may be using.
	for _, t := range params.Validator.PubKeyTypes {
		if !slices.Contains(nextParams.Validator.PubKeyTypes, t) {
			return nil, fmt.Errorf("cannot remove pubkey type %q from Validator.PubKeyTypes: existing validators may still use it", t)
		}
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)

	if err := params.ValidateUpdate(&consensusParams, sdkCtx.BlockHeader().Height); err != nil {
		return nil, err
	}

	if err := k.ParamsStore.Set(ctx, nextParams.ToProto()); err != nil {
		return nil, err
	}

	if err := k.event.EventManager(ctx).EmitKV(
		ctx,
		"update_consensus_params",
		event.Attribute{Key: "authority", Value: msg.Authority},
		event.Attribute{Key: "parameters", Value: consensusParams.String()}); err != nil {
		return nil, err
	}

	return &types.MsgUpdateParamsResponse{}, nil
}
