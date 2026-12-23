// sdma_flit_gate.v
// Purely combinational (0-SRAM) PCIe 64-byte Flit-Aware Bypass Gate &
// 2-bit PTE Compressibility Hint Generator.
//
// Literature Provenance:
//   - MAG-Aware (Lal et al., IEEE CAL '20): memory-access-granularity / flit-aware bypass.
//     Ref: docs/references/2020_CAL_MAG-Aware-Compression_Lal.pdf
//   - HTC (Renz & Lal, CF '25): high-throughput GPU compression simplifications.
//     Ref: docs/references/2025_CF_HighThroughputCompression_Renz.pdf
//   - FinePack (Muthukrishnan et al., HPCA '23): PCIe transfer framing & packet quantization.
//     Ref: docs/references/2023_HPCA_FinePack_Muthukrishnan.pdf
// Exact flit formula matching mgpusim/timing/pagemigrationcontroller/pmc.go:
//   raw_flits  = (raw_bytes  + 16 + 63) >> 6   (16 B raw TLP header)
//   comp_flits = (comp_bytes + 20 + 63) >> 6   (20 B compressed TLP header + CRC)
//   bypass     = flit_gate_en && (comp_flits >= raw_flits)
`timescale 1ns/1ps

module sdma_flit_gate #(
    parameter BYTE_W = 14 // supports up to 16,383 B (covers 64 B..4,096 B pages)
) (
    input  wire              flit_gate_en,
    input  wire              cong_gate_open, // 0 -> bypassed by congestion gate
    input  wire [BYTE_W-1:0] raw_bytes,
    input  wire [BYTE_W-1:0] comp_bytes,
    output wire [BYTE_W-7:0] raw_flits,
    output wire [BYTE_W-7:0] comp_flits,
    output wire              flit_bypass,    // 1 = bypass due to non-flit savings
    output wire              emit_compressed,// 1 = send compressed, 0 = send raw
    output wire [1:0]        pte_hint        // 00=untested, 01=bypass, 10=mod, 11=high
);

    // Add framing + 63, then shift right by 6 (ceil division by 64 B flit)
    wire [BYTE_W:0] raw_plus  = {1'b0, raw_bytes}  + 15'd79; // 16 + 63
    wire [BYTE_W:0] comp_plus = {1'b0, comp_bytes} + 15'd83; // 20 + 63

    assign raw_flits  = raw_plus[BYTE_W:6];
    assign comp_flits = comp_plus[BYTE_W:6];

    wire no_byte_saving = (comp_bytes >= raw_bytes);
    wire no_flit_saving = (comp_flits >= raw_flits);

    assign flit_bypass     = cong_gate_open && (flit_gate_en ? no_flit_saving : no_byte_saving);
    assign emit_compressed = cong_gate_open && !flit_bypass;

    // 2-bit PTE compressibility feedback hint (for LIBRA cost threshold):
    //   comp_bytes * 5 <= raw_bytes * 2  (~<=40%, CR >= 2.5x) -> 11 (high)
    //   comp_bytes * 4 <= raw_bytes * 3  (~<=75%, CR >= 1.33x) -> 10 (moderate)
    //   otherwise                                               -> 01 (bypass)
    wire [BYTE_W+2:0] comp_x4 = {comp_bytes, 2'b00};
    wire [BYTE_W+2:0] comp_x5 = comp_x4 + {3'b000, comp_bytes};
    wire [BYTE_W+2:0] raw_x2  = {1'b0, raw_bytes, 1'b0};
    wire [BYTE_W+2:0] raw_x3  = raw_x2 + {3'b000, raw_bytes};

    wire high_cr = (comp_x5 <= raw_x2);
    wire mod_cr  = (comp_x4 <= raw_x3);

    assign pte_hint = !cong_gate_open ? 2'b00 :
                      !emit_compressed ? 2'b01 :
                      high_cr          ? 2'b11 :
                      mod_cr           ? 2'b10 : 2'b01;

endmodule
