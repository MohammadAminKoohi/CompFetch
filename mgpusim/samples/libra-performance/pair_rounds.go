package main

import "github.com/sarchlab/mgpusim/v3/driver"

// pairRounds pairs corresponding original commands from two disjoint pairs.
// A round ends before either scratch output can be overwritten. Output copies
// must run after BOTH kernels finish: their native cache flush is global.
// This explicit experiment changes admission, not either pair's dependencies.
func pairRounds(p sharedCommands) [][]int {
	require(len(p.Regions) == 2 && len(p.Parked)%2 == 0, "pair rounds require two independent pairs")
	a, b := p.Regions[0], p.Regions[1]
	adjacent := a.Producer == 1 && a.Consumer == 2 && b.Producer == 3 && b.Consumer == 4
	crossRC := a.Producer == 1 && a.Consumer == 3 && b.Producer == 2 && b.Consumer == 4
	require((adjacent || crossRC) &&
		(uint64(a.Address)+a.Bytes <= uint64(b.Address) || uint64(b.Address)+b.Bytes <= uint64(a.Address)), "overlapping or incompatible pair regions")
	half := len(p.Parked) / 2
	delta := 2
	if crossRC {
		delta = 1
	}
	var rounds [][]int
	for i := 0; i < half; i++ {
		j := half + i
		require(p.GPU[i]+delta == p.GPU[j] && p.Phase[i] == p.Phase[j] && p.Offset[i] == p.Offset[j], "incompatible pair dependencies")
		rounds = append(rounds, []int{i, j})
	}
	return rounds
}

// Original argument/code/packet H2D commands may flush every GPU, including
// when their own addresses are fresh: Context marks all buffers dirty after a
// kernel. Finish ALL uploads before admitting either launch. No flush is made
// lossless here and no native barrier is bypassed.
func runPairRound(p sharedCommands, round []int, run func()) {
	launches := make([]*driver.LaunchKernelCommand, len(round))
	for slot, i := range round {
		q := p.Queues[p.GPU[i]-1]
		for j, cmd := range p.Parked[i] {
			if k, ok := cmd.(*driver.LaunchKernelCommand); ok {
				require(j == len(p.Parked[i])-1 && launches[slot] == nil, "pair command must end with one original kernel")
				launches[slot] = k
			} else {
				_, ok := cmd.(*driver.MemCopyH2DCommand)
				require(ok && launches[slot] == nil, "unsupported pair preparation command")
				q.Enqueue(cmd)
			}
		}
		require(launches[slot] != nil, "missing pair kernel")
	}
	run()
	for _, q := range p.Queues {
		require(q.NumCommand() == 0, "pair upload pending before kernel admission")
	}
	for slot, i := range round {
		p.Queues[p.GPU[i]-1].Enqueue(launches[slot])
	}
	run()
	for _, q := range p.Queues {
		require(q.NumCommand() == 0, "pair kernel pending before output flush")
	}
}
