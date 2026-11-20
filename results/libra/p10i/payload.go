// Read-only host payload identity. Run from mgpusim; no simulator operations.
package main
import("encoding/binary";"encoding/json";"os";"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir";"github.com/sarchlab/mgpusim/v3/kernels")
func main(){c:=kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco","FIR");json.NewEncoder(os.Stdout).Encode(map[string]int{"code_bytes":len(c.Data),"argument_bytes":binary.Size(fir.KernelArgs{}),"packet_bytes":binary.Size(kernels.HsaKernelDispatchPacket{})})}
