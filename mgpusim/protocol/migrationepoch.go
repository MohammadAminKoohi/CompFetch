package protocol

import "github.com/sarchlab/akita/v3/mem/vm"

// MigrationControl is optional correlation on the existing driver/CP commands.
// It adds no modeled delay or action. Nil Migration retains legacy semantics.
type MigrationControl struct {
	PageSelective   bool   // explicit page-close/drain/flush protocol; no global producer pause
	BeforeCopy      bool   // distinct correlated early-restart subphase, not post-copy completion
	RestartPart     string // early GPU control: "receivers" or "compute"; empty preserves global restart
	ProducerClosure bool   // existing shootdown envelope, CU/AT closure only; no cache reset.
	Migration       *vm.MigrationToken
	RespondTo       string
	Bytes           uint64
	Failure         string
}

func (m *MigrationControl) MigrationControlInfo() *MigrationControl { return m }
