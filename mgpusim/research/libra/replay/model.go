package replay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
)

// ModelConfig is an explicit common counterfactual scenario, not measured placement.
type ModelConfig struct {
	Origin          string      `json:"origin"`
	Initial         []Placement `json:"initial_owners"`
	Capacity        []Space     `json:"capacity"`
	Retention       string      `json:"source_retention"`
	Completion      string      `json:"completion"`
	AccessThreshold uint64      `json:"access_threshold"`
}
type Placement struct {
	Page  ppc.PageKey
	Owner int
}
type Space struct {
	GPU       int
	FreePages uint64
	CanMap    bool
}

func (m ModelConfig) validate() error {
	if m.Origin != "synthetic_fixture" || (m.Retention != "retain_source" && m.Retention != "ideal_reclaim") || m.Completion != "zero_service_after_reference" || m.AccessThreshold == 0 || len(m.Initial) == 0 || len(m.Capacity) == 0 || len(m.Capacity) > 8 {
		return fmt.Errorf("invalid explicit counterfactual assumptions")
	}
	seen := map[ppc.PageKey]bool{}
	gpus := map[int]bool{}
	for _, c := range m.Capacity {
		if c.GPU < 1 || gpus[c.GPU] {
			return fmt.Errorf("invalid capacity GPU")
		}
		gpus[c.GPU] = true
	}
	for _, p := range m.Initial {
		if p.Page.PID == 0 || p.Page.VPN > (1<<36)-1 || p.Owner < 1 || !gpus[p.Owner] || seen[p.Page] {
			return fmt.Errorf("invalid/duplicate initial page placement")
		}
		seen[p.Page] = true
	}
	return nil
}

// Reference is a fixed exogenous demand. Read/write is retained; all policies
// model one exclusive owner and no replication or value modification.
type Reference struct {
	Event mmp.Event
	Write bool
}
type ModelStats struct {
	DemandMappingIntentions, PrefetchMappingIntentions                                                                                                  uint64
	Demands, Reads, Writes, Local, Remote, UnknownOwner, Migrations, MigrationBytes, MappingIntentions, CapacityRejected, Deferred, Rejected, Proposals uint64
	Cost                                                                                                                                                *string `json:"modeled_remote_plus_migration_cost"`
	Unit                                                                                                                                                string
	CostEvidence                                                                                                                                        string
	InitialHash                                                                                                                                         string
}
type modelState struct {
	mapped   map[ppc.PageKey]map[int]bool
	cfg      ModelConfig
	owners   map[ppc.PageKey]int
	free     map[int]uint64
	maps     map[int]bool
	counters map[ppc.PageKey]map[int]uint64
	stats    ModelStats
	cost     *ppc.Costs
}

func newModel(c ModelConfig, cost *ppc.Costs) *modelState {
	m := &modelState{mapped: map[ppc.PageKey]map[int]bool{}, cfg: c, owners: map[ppc.PageKey]int{}, free: map[int]uint64{}, maps: map[int]bool{}, counters: map[ppc.PageKey]map[int]uint64{}, cost: cost}
	b, _ := json.Marshal(struct {
		Model ModelConfig
		Costs *ppc.Costs
	}{c, cost})
	sum := sha256.Sum256(b)
	m.stats.InitialHash = hex.EncodeToString(sum[:])
	for _, p := range c.Initial {
		m.owners[p.Page] = p.Owner
		m.mapped[p.Page] = map[int]bool{p.Owner: true}
	}
	for _, v := range c.Capacity {
		m.free[v.GPU] = v.FreePages
		m.maps[v.GPU] = v.CanMap
	}
	return m
}
func (m *modelState) reference(r Reference) error {
	if _, ok := m.maps[r.Event.GPU]; !ok {
		return fmt.Errorf("reference GPU outside common scenario")
	}
	k := ppc.PageKey{PID: r.Event.PID, VPN: r.Event.VPN}
	m.stats.Demands++
	if r.Write {
		m.stats.Writes++
	} else {
		m.stats.Reads++
	}
	owner, ok := m.owners[k]
	if !ok {
		m.stats.UnknownOwner++
		return fmt.Errorf("counterfactual demand lacks explicit initial owner: %v", k)
	}
	if owner == r.Event.GPU {
		m.stats.Local++
	} else {
		if !m.maps[r.Event.GPU] {
			return fmt.Errorf("fixed remote demand requires unsupported mapping service")
		}
		if !m.mapped[k][r.Event.GPU] {
			m.mapped[k][r.Event.GPU] = true
			m.stats.DemandMappingIntentions++
			m.stats.MappingIntentions++
		}
		m.stats.Remote++
		if m.counters[k] == nil {
			m.counters[k] = map[int]uint64{}
		}
		m.counters[k][r.Event.GPU]++
	}
	return nil
}
func (m *modelState) move(k ppc.PageKey, to int) bool {
	from, ok := m.owners[k]
	if !ok || from == to {
		return false
	}
	if m.free[to] == 0 || !m.maps[to] {
		m.stats.CapacityRejected++
		return false
	}
	m.free[to]--
	if m.cfg.Retention == "ideal_reclaim" {
		m.free[from]++
	}
	m.owners[k] = to
	m.mapped[k] = map[int]bool{to: true}
	delete(m.counters, k)
	m.stats.Migrations++
	m.stats.MigrationBytes += 4096
	return true
}
func (m *modelState) finish() ModelStats {
	s := m.stats
	if m.cost != nil {
		n := new(big.Int).Mul(new(big.Int).SetUint64(s.Remote), new(big.Int).SetUint64(m.cost.Remote.Value))
		n.Add(n, new(big.Int).Mul(new(big.Int).SetUint64(s.Migrations), new(big.Int).SetUint64(m.cost.Migration.Value)))
		v := n.String()
		s.Cost = &v
		s.Unit = m.cost.Remote.Unit
		s.CostEvidence = m.cost.Evidence
	}
	return s
}

// CompareBaselines uses the identical initial scenario and after-reference
// completion rule. No baseline writes the LIBRA coordinator or observed records.
func CompareBaselines(refs []Reference, c ModelConfig, cost ppc.Costs) (map[string]ModelStats, error) {
	out, _, err := CompareBaselinesDetailed(refs, c, cost)
	return out, err
}

// AnalyticalStep accounts each fixed demand and subsequent hypothetical action.
type AnalyticalStep struct {
	Class                   string
	Policy                  string
	Reference               Reference
	OwnerBefore, OwnerAfter int
	Remote                  bool
	MoveConfirmed           bool
	DemandMapping           bool
	CapacityRejected        bool
	ModeledCost             string
	Unit                    string
	CostEvidence            string
}

func CompareBaselinesDetailed(refs []Reference, c ModelConfig, cost ppc.Costs) (map[string]ModelStats, []AnalyticalStep, error) {
	if e := c.validate(); e != nil {
		return nil, nil, e
	}
	if _, _, e := ppc.Equation2(cost, 0, 1); e != nil {
		return nil, nil, e
	}
	out := map[string]ModelStats{}
	steps := []AnalyticalStep{}
	for _, policy := range []string{"no_migrate", "on_touch", "access_counter"} {
		m := newModel(c, &cost)
		for _, r := range refs {
			k := ppc.PageKey{PID: r.Event.PID, VPN: r.Event.VPN}
			before := m.owners[k]
			beforeMappings := m.stats.DemandMappingIntentions
			beforeMoves := m.stats.Migrations
			beforeReject := m.stats.CapacityRejected
			if e := m.reference(r); e != nil {
				return nil, nil, e
			}

			if m.owners[k] != r.Event.GPU && (policy == "on_touch" || (policy == "access_counter" && m.counters[k][r.Event.GPU] >= c.AccessThreshold)) {
				m.stats.Proposals++
				m.move(k, r.Event.GPU)
			}
			step := AnalyticalStep{Class: "analytical_counterfactual", Policy: policy, Reference: r, OwnerBefore: before, OwnerAfter: m.owners[k], Remote: before != r.Event.GPU, MoveConfirmed: m.stats.Migrations > beforeMoves, DemandMapping: m.stats.DemandMappingIntentions > beforeMappings, CapacityRejected: m.stats.CapacityRejected > beforeReject, Unit: cost.Remote.Unit, CostEvidence: cost.Evidence}
			v := new(big.Int)
			if step.Remote {
				v.SetUint64(cost.Remote.Value)
			}
			if step.MoveConfirmed {
				v.Add(v, new(big.Int).SetUint64(cost.Migration.Value))
			}
			step.ModeledCost = v.String()
			steps = append(steps, step)
		}
		out[policy] = m.finish()
	}
	return out, steps, nil
}

// OracleCost is an exact finite-stream minimum for the remote+move objective.
// Different pages are separable only when each GPU has at least len(refs) free
// frames, proving capacity nonbinding. One-page bounded capacities are solved
// exactly by owner+free-frame dynamic programming. Other coupling is rejected.
func OracleCost(refs []Reference, c ModelConfig, cost ppc.Costs) (string, error) {
	if e := c.validate(); e != nil {
		return "", e
	}
	if _, _, e := ppc.Equation2(cost, 0, 1); e != nil {
		return "", e
	}
	if len(refs) > 20000 {
		return "", fmt.Errorf("oracle reference bound")
	}
	groups := map[ppc.PageKey][]Reference{}
	for _, r := range refs {
		k := ppc.PageKey{PID: r.Event.PID, VPN: r.Event.VPN}
		groups[k] = append(groups[k], r)
	}
	nonbinding := true
	for _, s := range c.Capacity {
		if s.FreePages < uint64(len(refs)) {
			nonbinding = false
		}
	}
	if len(groups) > 1 && !nonbinding {
		return "", fmt.Errorf("oracle unsupported shared-capacity coupling")
	}
	keys := []ppc.PageKey{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].PID != keys[j].PID {
			return keys[i].PID < keys[j].PID
		}
		return keys[i].VPN < keys[j].VPN
	})
	total := new(big.Int)
	for _, k := range keys {
		owner := 0
		for _, p := range c.Initial {
			if p.Page == k {
				owner = p.Owner
				break
			}
		}
		if owner == 0 {
			return "", fmt.Errorf("oracle unknown initial owner")
		}
		ids := []int{}
		free := []uint64{}
		can := []bool{}
		spaces := append([]Space(nil), c.Capacity...)
		sort.Slice(spaces, func(i, j int) bool { return spaces[i].GPU < spaces[j].GPU })
		for _, s := range spaces {
			ids = append(ids, s.GPU)
			free = append(free, s.FreePages)
			can = append(can, s.CanMap)
		}
		type node struct {
			owner int
			free  []uint64
			cost  *big.Int
		}
		states := []node{{owner, free, new(big.Int)}}
		for _, r := range groups[k] {
			next := map[string]node{}
			put := func(n node) {
				parts := []string{fmt.Sprint(n.owner)}
				for _, v := range n.free {
					parts = append(parts, fmt.Sprint(v))
				}
				id := strings.Join(parts, ":")
				if old, ok := next[id]; !ok || n.cost.Cmp(old.cost) < 0 {
					next[id] = n
				}
			}
			for _, n := range states {
				base := new(big.Int).Set(n.cost)
				if n.owner != r.Event.GPU {
					base.Add(base, new(big.Int).SetUint64(cost.Remote.Value))
				}
				put(node{n.owner, n.free, base})
				for i, to := range ids {
					if to == n.owner || n.free[i] == 0 || !can[i] {
						continue
					}
					f := append([]uint64(nil), n.free...)
					f[i]--
					if c.Retention == "ideal_reclaim" {
						for j, g := range ids {
							if g == n.owner {
								f[j]++
							}
						}
					}
					v := new(big.Int).Add(base, new(big.Int).SetUint64(cost.Migration.Value))
					if nonbinding {
						f = free
					}
					put(node{to, f, v})
				}
			}
			if len(next) > 100000 {
				return "", fmt.Errorf("oracle state bound")
			}
			states = states[:0]
			order := []string{}
			for k := range next {
				order = append(order, k)
			}
			sort.Strings(order)
			for _, k := range order {
				states = append(states, next[k])
			}
		}
		var best *big.Int
		for _, n := range states {
			if best == nil || n.cost.Cmp(best) < 0 {
				best = n.cost
			}
		}
		total.Add(total, best)
	}
	return total.String(), nil
}
