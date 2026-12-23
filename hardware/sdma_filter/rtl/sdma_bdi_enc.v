// sdma_bdi_enc.v
// Purely combinational (0-SRAM) 256-bit (8 x 32-bit word) Base-Delta-Immediate
// encoder & inverse decoder. Mirrors mgpusim/compression/dma_chunk.go:
//
// Literature Provenance:
//   - BDI (Pekhimenko et al., PACT '12): base + signed 8/16-bit delta encoding.
//     Ref: docs/references/2012_PACT_BDI_Pekhimenko.pdf
//   base = word[0]
//   mode 2'b00 (BDI-Zero): all deltas == 0          -> 1B tag + 4B base = 5B
//   mode 2'b01 (BDI-8):    all deltas in [-128,127] -> 1B tag + 4B base + 8B = 13B
//   mode 2'b10 (BDI-16):   all deltas in [-32768,32767] -> 1B tag + 4B base + 16B = 21B
//   mode 2'b11 (BDI-Fail): raw fallback             -> 32B (not compressible)
// Note: Signed range checks use sign-bit replication equality (no wide comparators).
`timescale 1ns/1ps

module sdma_bdi_enc (
    input  wire [255:0] in_data,
    output wire [31:0]  base_word,
    output wire [1:0]   bdi_mode,      // 00=zero, 01=bdi8, 10=bdi16, 11=fail
    output wire         compressible,
    output reg  [159:0] packed_deltas, // up to 16 bytes (8 x int16)
    output wire [5:0]   total_bytes    // 1B tag + 4B base + deltas (5, 13, 21, or 32)
);

    wire [31:0] w [0:7];
    wire [31:0] d [0:7];
    wire [7:0]  is_zero;
    wire [7:0]  is_int8;
    wire [7:0]  is_int16;

    assign base_word = in_data[31:0];

    genvar i;
    generate
        for (i = 0; i < 8; i = i + 1) begin : gen_delta
            assign w[i]        = in_data[i*32 +: 32];
            assign d[i]        = w[i] - base_word;
            assign is_zero[i]  = (d[i] == 32'd0);
            // Modulo 2^32 wraparound check: safe because decoder computes base + sext(delta)
            // matching int8/int16 exact signed delta in [-128,127] / [-32768,32767]
            assign is_int8[i]  = (d[i][31:7]  == {25{d[i][7]}});
            assign is_int16[i] = (d[i][31:15] == {17{d[i][15]}});
        end
    endgenerate

    wire all_zero  = (&is_zero);
    wire all_int8  = (&is_int8);
    wire all_int16 = (&is_int16);

    assign bdi_mode     = all_zero  ? 2'b00 :
                          all_int8  ? 2'b01 :
                          all_int16 ? 2'b10 : 2'b11;
    assign compressible = (bdi_mode != 2'b11);
    assign total_bytes  = (bdi_mode == 2'b00) ? 6'd5  :
                          (bdi_mode == 2'b01) ? 6'd13 :
                          (bdi_mode == 2'b10) ? 6'd21 : 6'd32;

    integer idx;
    always @(*) begin
        packed_deltas = 160'd0;
        case (bdi_mode)
            2'b00: packed_deltas = 160'd0;
            2'b01: begin
                for (idx = 0; idx < 8; idx = idx + 1) begin
                    packed_deltas[idx*8 +: 8] = d[idx][7:0];
                end
            end
            2'b10: begin
                for (idx = 0; idx < 8; idx = idx + 1) begin
                    packed_deltas[idx*16 +: 16] = d[idx][15:0];
                end
            end
            default: packed_deltas = 160'd0;
        endcase
    end

endmodule

// Inverse purely combinational BDI decoder (for round-trip verification)
module sdma_bdi_dec (
    input  wire [31:0]  base_word,
    input  wire [1:0]   bdi_mode,
    input  wire [159:0] packed_deltas,
    output reg  [255:0] out_data
);

    integer idx;
    reg [31:0] delta_ext;
    always @(*) begin
        out_data = 256'd0;
        for (idx = 0; idx < 8; idx = idx + 1) begin
            case (bdi_mode)
                2'b00:   delta_ext = 32'd0;
                2'b01:   delta_ext = {{24{packed_deltas[idx*8+7]}}, packed_deltas[idx*8 +: 8]};
                2'b10:   delta_ext = {{16{packed_deltas[idx*16+15]}}, packed_deltas[idx*16 +: 16]};
                default: delta_ext = 32'd0;
            endcase
            out_data[idx*32 +: 32] = base_word + delta_ext;
        end
    end

endmodule
