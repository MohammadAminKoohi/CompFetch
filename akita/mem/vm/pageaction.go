package vm

import "github.com/sarchlab/akita/v3/sim"

// MaxPageActionHistory bounds retained action identities, not concurrent native
// services or hardware queue capacity. The ordinary pilot default is unchanged.
const MaxPageActionHistory = 4096

// PageActionReq is an explicit CPU/MMU control operation, never a demand or
// fabricated far fault. Expected names the committed native allocation/version.
type PageActionReq struct {
	sim.MsgMeta
	DecisionID, PredictionRequestID   string
	EventID                           uint64
	PID                               PID
	VAddr                             uint64
	Requester, CU, Destination, Owner uint64
	Expected                          MappingIdentity
	Kind                              string // map or migrate; no CPU first-touch or repeated movement
}

func (r *PageActionReq) Meta() *sim.MsgMeta { return &r.MsgMeta }

// PageActionRsp acknowledges actual native completion, not logical admission.
type PageActionRsp struct {
	sim.MsgMeta
	RespondTo, DecisionID, Failure string
	Page                           Page
	Binding                        MappingIdentity
	Visibility                     *VisibilityToken
	Epoch                          *MigrationSnapshot
}

func (r *PageActionRsp) Meta() *sim.MsgMeta { return &r.MsgMeta }
func (r *PageActionRsp) GetRspTo() string   { return r.RespondTo }

var HookPageAction = &sim.HookPos{Name: "Native proactive page action"}

type PageActionObservation struct {
	Request  PageActionReq
	Stage    string
	Response *PageActionRsp
	// Read-only admission evidence; Ready ACKs and demand joins are not new
	// proactive services. No scheduling or policy input depends on this field.
	NewMappingService bool `json:",omitempty"`
}
