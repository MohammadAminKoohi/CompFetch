package vm

import "github.com/sarchlab/akita/v3/sim"

// MigrationObservation is a synchronous, read-only snapshot. Observers must not
// mutate Req or schedule work. These hooks do not define paper far faults.
type MigrationObservation struct {
	Epoch *MigrationSnapshot
	Req   *TranslationReq
	Page  Page
}

var HookMigrationTrigger = &sim.HookPos{Name: "VM migration trigger"}
var HookMigrationStart = &sim.HookPos{Name: "VM migration start"}
var HookMigrationComplete = &sim.HookPos{Name: "VM migration complete"}

// TLBObservation preserves the actual incoming-to-downstream relationship,
// including the representative transaction shared by an MSHR population.
type TLBObservation struct {
	Req, BottomReq *TranslationReq
	Rewalk         bool
}

var HookTLBMiss = &sim.HookPos{Name: "VM TLB miss accepted"}
var HookTLBMerge = &sim.HookPos{Name: "VM TLB MSHR merge"}

type VisibilityObservation struct {
	Req   *TranslationReq
	Proof VisibilityProof
}

var HookVisibilityFault = &sim.HookPos{Name: "Tier1 demand visibility fault"}
var HookVisibilityGrant = &sim.HookPos{Name: "Tier1 demand visibility grant"}
var HookVisibilityFailure = &sim.HookPos{Name: "Tier1 demand visibility failure"}
var HookTranslationPermissionFailure = &sim.HookPos{Name: "Tier1 cached translation permission failure"}
