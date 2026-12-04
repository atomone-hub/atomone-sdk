package v1

import (
	errorsmod "cosmossdk.io/errors"

	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	sdktx "github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/cosmos/cosmos-sdk/x/authz"
	"github.com/cosmos/cosmos-sdk/x/gov/types"
	"github.com/cosmos/cosmos-sdk/x/gov/types/v1beta1"
)

// maxAuthzNestingDepth bounds how deep authz.MsgExec wrappers are inspected
// in a proposal message. Nesting depth beyond this limit is rejected altogether.
const maxAuthzNestingDepth = 8

// Bounds on constitution-amendment inputs. Amendments are executed by the gov
// EndBlocker (no gas meter) with O(constitution-size) string/store work per
// message, so both the amendment diff and the constitution itself must be
// explicitly size-bounded to prevent unbounded unmetered CPU churn and
// cumulative constitution growth via passed proposals.
const (
	// MaxConstitutionAmendmentLength is the maximum byte size of a single
	// constitution-amendment diff accepted in a proposal message. It must
	// comfortably cover a whole-constitution rewrite as one diff (the live
	// constitution is ~42 KB, so a full-text replacement is an ~85 KB diff).
	MaxConstitutionAmendmentLength = 256 * 1024

	// MaxConstitutionLength is the maximum byte size of the stored
	// constitution; applying an amendment that would grow the constitution
	// past this bound fails.
	MaxConstitutionLength = 2 * 1024 * 1024

	// MaxProposalMessages bounds the number of messages a single proposal may
	// carry, capping the total EndBlocker work a passed proposal can request.
	MaxProposalMessages = 200
)

var (
	_, _, _, _, _, _, _, _, _, _, _, _, _ sdk.Msg                            = &MsgSubmitProposal{}, &MsgDeposit{}, &MsgVote{}, &MsgVoteWeighted{}, &MsgExecLegacyContent{}, &MsgUpdateParams{}, &MsgProposeConstitutionAmendment{}, &MsgProposeLaw{}, &MsgCreateGovernor{}, &MsgEditGovernor{}, &MsgDelegateGovernor{}, &MsgUndelegateGovernor{}, &MsgUpdateGovernorStatus{}
	_, _                                  codectypes.UnpackInterfacesMessage = &MsgSubmitProposal{}, &MsgExecLegacyContent{}
)

// NewMsgSubmitProposal creates a new MsgSubmitProposal.
func NewMsgSubmitProposal(
	messages []sdk.Msg,
	initialDeposit sdk.Coins,
	proposer, metadata, title, summary string,
) (*MsgSubmitProposal, error) {
	m := &MsgSubmitProposal{
		InitialDeposit: initialDeposit,
		Proposer:       proposer,
		Metadata:       metadata,
		Title:          title,
		Summary:        summary,
	}

	anys, err := sdktx.SetMsgs(messages)
	if err != nil {
		return nil, err
	}

	m.Messages = anys

	return m, nil
}

// GetMsgs unpacks m.Messages Any's into sdk.Msg's
func (m *MsgSubmitProposal) GetMsgs() ([]sdk.Msg, error) {
	return sdktx.GetMsgs(m.Messages, "sdk.MsgProposal")
}

// SetMsgs packs sdk.Msg's into m.Messages Any's
// NOTE: this will overwrite any existing messages
func (m *MsgSubmitProposal) SetMsgs(msgs []sdk.Msg) error {
	anys, err := sdktx.SetMsgs(msgs)
	if err != nil {
		return err
	}

	m.Messages = anys
	return nil
}

// UnpackInterfaces implements UnpackInterfacesMessage.UnpackInterfaces
func (m MsgSubmitProposal) UnpackInterfaces(unpacker codectypes.AnyUnpacker) error {
	return sdktx.UnpackInterfaces(unpacker, m.Messages)
}

// NewMsgDeposit creates a new MsgDeposit instance
func NewMsgDeposit(depositor sdk.AccAddress, proposalID uint64, amount sdk.Coins) *MsgDeposit {
	return &MsgDeposit{proposalID, depositor.String(), amount}
}

// NewMsgVote creates a message to cast a vote on an active proposal
func NewMsgVote(voter sdk.AccAddress, proposalID uint64, option VoteOption, metadata string) *MsgVote {
	return &MsgVote{proposalID, voter.String(), option, metadata}
}

// NewMsgVoteWeighted creates a message to cast a vote on an active proposal
func NewMsgVoteWeighted(voter sdk.AccAddress, proposalID uint64, options WeightedVoteOptions, metadata string) *MsgVoteWeighted {
	return &MsgVoteWeighted{proposalID, voter.String(), options, metadata}
}

// NewMsgExecLegacyContent creates a new MsgExecLegacyContent instance.
func NewMsgExecLegacyContent(content *codectypes.Any, authority string) *MsgExecLegacyContent {
	return &MsgExecLegacyContent{
		Content:   content,
		Authority: authority,
	}
}

// ValidateBasic implements the sdk.Msg interface.
func (c MsgExecLegacyContent) ValidateBasic() error {
	_, err := sdk.AccAddressFromBech32(c.Authority)
	if err != nil {
		return err
	}

	return nil
}

// UnpackInterfaces implements UnpackInterfacesMessage.UnpackInterfaces
func (c MsgExecLegacyContent) UnpackInterfaces(unpacker codectypes.AnyUnpacker) error {
	var content v1beta1.Content
	return unpacker.UnpackAny(c.Content, &content)
}

func NewMsgProposeConstitutionAmendment(authority sdk.AccAddress, amendment string) *MsgProposeConstitutionAmendment {
	return &MsgProposeConstitutionAmendment{
		Authority: authority.String(),
		Amendment: amendment,
	}
}

// ValidateBasic implements the sdk.Msg interface.
func (msg MsgProposeConstitutionAmendment) ValidateBasic() error {
	if msg.Amendment == "" {
		return types.ErrInvalidProposalContent.Wrap("amendment cannot be empty")
	}

	if len(msg.Amendment) > MaxConstitutionAmendmentLength {
		return types.ErrInvalidProposalContent.Wrapf("amendment length exceeds maximum of %d bytes", MaxConstitutionAmendmentLength)
	}

	_, err := types.ParseUnifiedDiff(msg.Amendment)
	if err != nil {
		return types.ErrInvalidProposalContent.Wrap(err.Error())
	}

	return nil
}

func (msg MsgProposeConstitutionAmendment) IsProposalKindConstitutionAmendment() {}

func (msg MsgProposeLaw) IsProposalKindLaw() {}

// NewMsgCreateGovernor creates a new MsgCreateGovernor instance
func NewMsgCreateGovernor(address sdk.AccAddress, description GovernorDescription) *MsgCreateGovernor {
	return &MsgCreateGovernor{Address: address.String(), Description: description}
}

// ValidateBasic implements the sdk.Msg interface.
func (msg MsgCreateGovernor) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.GetAddress()); err != nil {
		return err
	}

	if _, err := msg.GetDescription().EnsureLength(); err != nil {
		return types.ErrInvalidGovernanceDescription.Wrap(err.Error())
	}
	return nil
}

// NewMsgEditGovernor creates a new MsgEditGovernor instance
func NewMsgEditGovernor(addr sdk.AccAddress, description GovernorDescription) *MsgEditGovernor {
	return &MsgEditGovernor{Address: addr.String(), Description: description}
}

// ValidateBasic implements the sdk.Msg interface.
func (msg MsgEditGovernor) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.GetAddress()); err != nil {
		return err
	}

	if _, err := msg.GetDescription().EnsureLength(); err != nil {
		return types.ErrInvalidGovernanceDescription.Wrap(err.Error())
	}
	return nil
}

// NewMsgDelegateGovernor creates a new MsgDelegateGovernor instance
func NewMsgDelegateGovernor(delegator sdk.AccAddress, governor types.GovernorAddress) *MsgDelegateGovernor {
	return &MsgDelegateGovernor{DelegatorAddress: delegator.String(), GovernorAddress: governor.String()}
}

// ValidateBasic implements the sdk.Msg interface.
func (msg MsgDelegateGovernor) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.GetDelegatorAddress()); err != nil {
		return err
	}
	if _, err := types.GovernorAddressFromBech32(msg.GetGovernorAddress()); err != nil {
		return err
	}
	return nil
}

// NewMsgUndelegateGovernor creates a new MsgUndelegateGovernor instance
func NewMsgUndelegateGovernor(delegator sdk.AccAddress) *MsgUndelegateGovernor {
	return &MsgUndelegateGovernor{DelegatorAddress: delegator.String()}
}

// ValidateBasic implements the sdk.Msg interface.
func (msg MsgUndelegateGovernor) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.GetDelegatorAddress()); err != nil {
		return err
	}
	return nil
}

// NewMsgUpdateGovernorStatus creates a new MsgUpdateGovernorStatus instance
func NewMsgUpdateGovernorStatus(address sdk.AccAddress, status GovernorStatus) *MsgUpdateGovernorStatus {
	return &MsgUpdateGovernorStatus{Address: address.String(), Status: status}
}

// ValidateBasic implements the sdk.Msg interface.
func (msg MsgUpdateGovernorStatus) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.GetAddress()); err != nil {
		return err
	}
	if !msg.GetStatus().IsValid() {
		return types.ErrInvalidGovernorStatus.Wrap(msg.GetStatus().String())
	}
	return nil
}

// ValidateBasic implements the sdk.Msg interface. It lets SubmitProposal reject
// invalid gov params before the proposal goes to a vote.
func (msg MsgUpdateParams) ValidateBasic() error {
	if _, err := sdk.AccAddressFromBech32(msg.Authority); err != nil {
		return sdkerrors.ErrInvalidAddress.Wrapf("invalid authority address: %s", err)
	}
	return msg.Params.ValidateBasic()
}

// ContainsSelfExecAsAuthority reports whether any of msgs is, or nests through
// authz.MsgExec wrappers whose grantee is the authority, a leaf message signed by the
// authority itself — i.e. an authz.MsgExec with grantee == granter == authority. Such
// a message executes its inner content without an authz grant and is able to bypass
// proposals inspections (e.g.proposal-kind classification), and has no legitimate use
// in a governance proposal.
func ContainsSelfExecAsAuthority(cdc codec.Codec, msgs []sdk.Msg, authority sdk.AccAddress) (bool, error) {
	for _, msg := range msgs {
		exec, ok := msg.(*authz.MsgExec)
		if !ok {
			continue
		}
		reaches, err := execReachesAuthority(cdc, exec, authority, 1)
		if err != nil {
			return false, err
		}
		if reaches {
			return true, nil
		}
	}
	return false, nil
}

// CountMessages returns the number of executable messages in msgs, including
// the messages nested in authz.MsgExec wrappers (bounded by
// maxAuthzNestingDepth). authz dispatches every inner message when the
// proposal executes, so message-count bounds must count them too.
func CountMessages(cdc codec.Codec, msgs []sdk.Msg) (int, error) {
	count := 0
	for _, msg := range msgs {
		count++
		exec, ok := msg.(*authz.MsgExec)
		if !ok {
			continue
		}
		nested, err := countExecMessages(cdc, exec, 1)
		if err != nil {
			return 0, err
		}
		count += nested
	}
	return count, nil
}

// countExecMessages counts the inner messages of an authz.MsgExec, recursing
// through nested MsgExec layers.
func countExecMessages(cdc codec.Codec, exec *authz.MsgExec, depth int) (int, error) {
	if depth > maxAuthzNestingDepth {
		return 0, errorsmod.Wrap(types.ErrInvalidProposalMsg, "authz nesting depth exceeded")
	}
	count := 0
	for _, anyInner := range exec.Msgs {
		var inner sdk.Msg
		if err := cdc.UnpackAny(anyInner, &inner); err != nil {
			// authz must unpack inner messages to dispatch them, so a message the
			// codec cannot unpack can never execute; skipping it is safe.
			continue
		}
		count++
		if innerExec, ok := inner.(*authz.MsgExec); ok {
			nested, err := countExecMessages(cdc, innerExec, depth+1)
			if err != nil {
				return 0, err
			}
			count += nested
		}
	}
	return count, nil
}

// execReachesAuthority reports whether exec is a self-executing chain reaching a leaf
// signed by authority. The chain is self-executing only while every authz.MsgExec layer
// has authority as its grantee (authz dispatches inner messages without a grant only when
// granter == grantee). maxAuthzNestingDepth bounds the nesting inspected.
func execReachesAuthority(cdc codec.Codec, exec *authz.MsgExec, authority sdk.AccAddress, depth int) (bool, error) {
	if depth > maxAuthzNestingDepth {
		return false, errorsmod.Wrap(types.ErrInvalidProposalMsg, "authz nesting depth exceeded")
	}
	grantee, err := sdk.AccAddressFromBech32(exec.Grantee)
	if err != nil {
		return false, err
	}
	if !grantee.Equals(authority) {
		// A grant would be required at this layer; the chain cannot self-execute.
		return false, nil
	}
	for _, anyInner := range exec.Msgs {
		var inner sdk.Msg
		if err := cdc.UnpackAny(anyInner, &inner); err != nil {
			// An inner message the codec cannot unpack can never execute as the
			// authority (authz must unpack it to dispatch it), so it cannot be a
			// self-exec leaf — skipping it is safe.
			continue
		}
		if innerExec, ok := inner.(*authz.MsgExec); ok {
			reaches, err := execReachesAuthority(cdc, innerExec, authority, depth+1)
			if err != nil {
				return false, err
			}
			if reaches {
				return true, nil
			}
			continue
		}
		signers, _, err := cdc.GetMsgV1Signers(inner)
		if err != nil {
			return false, err
		}
		if len(signers) == 1 && authority.Equals(sdk.AccAddress(signers[0])) {
			return true, nil
		}
	}
	return false, nil
}
