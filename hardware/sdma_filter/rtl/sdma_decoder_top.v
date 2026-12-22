// sdma_decoder_top.v
// 2-stage pipelined stateless inline SDMA decoder (0 SRAM, 32 B/cycle @ 1 GHz).
// Reverses all 6 modes emitted by sdma_filter_top for exact bit-exact verification
// and honest bidirectional (Enc + Dec) hardware cost accounting.
`timescale 1ns/1ps

module sdma_decoder_top (
    input  wire         clk,
    input  wire         rst_n,
    input  wire         in_valid,
    input  wire [2:0]   in_codec,
    input  wire [255:0] in_payload,
    input  wire [7:0]   in_zero_mask,
    input  wire         in_zero_all,
    input  wire [31:0]  in_bdi_base,
    input  wire [1:0]   in_bdi_mode,
    input  wire [7:0]   in_fp_ref0,
    input  wire [7:0]   in_fp_ref1,
    input  wire [15:0]  in_fp_mask0,
    input  wire [7:0]   in_fp_mask1,
    input  wire         in_fp_use_b2,
    output reg          out_valid,
    output reg  [255:0] out_data
);

    localparam [2:0] CODEC_RAW           = 3'd0;
    localparam [2:0] CODEC_ZERO          = 3'd1;
    localparam [2:0] CODEC_BDI           = 3'd2;
    localparam [2:0] CODEC_FP32_EXP      = 3'd3;
    localparam [2:0] CODEC_FP16_EXP      = 3'd4;
    localparam [2:0] CODEC_FP32_SHUF_BDI = 3'd5;

    // Stage 1: parallel inverse decode
    wire [255:0] dec_zero;
    wire [255:0] dec_bdi;
    wire [255:0] dec_bdi_unshuf;
    wire [255:0] dec_exp;

    sdma_zero_unmask u_unmask (
        .nz_mask(in_zero_all ? 8'h00 : in_zero_mask),
        .packed_payload(in_payload),
        .out_data(dec_zero)
    );

    sdma_bdi_dec u_bdi_dec (
        .base_word(in_bdi_base),
        .bdi_mode(in_bdi_mode),
        .packed_deltas(in_payload[159:0]),
        .out_data(dec_bdi)
    );

    // FP32 4-lane shuffle is an involution: inverse == forward permutation
    sdma_fp_shuffle u_unshuf_fp32 (
        .in_data(dec_bdi),
        .mode(2'b01),
        .inverse(1'b1),
        .out_data(dec_bdi_unshuf)
    );

    sdma_exp_plane_dec u_exp_dec (
        .is_fp16(in_codec == CODEC_FP16_EXP),
        .fp32_ref_b3(in_fp_ref0),
        .fp32_ref_b2(in_fp_ref1),
        .fp32_diff_b3(in_fp_mask0[7:0]),
        .fp32_diff_b2(in_fp_mask1),
        .fp32_use_b2(in_fp_use_b2),
        .fp32_payload(in_payload),
        .fp16_ref_hi(in_fp_ref0),
        .fp16_diff_hi(in_fp_mask0),
        .fp16_payload(in_payload),
        .out_data(dec_exp)
    );

    reg         s1_valid;
    reg [255:0] s1_data;
    always @(posedge clk or negedge rst_n) begin
        if (!rst_n) begin
            s1_valid  <= 1'b0;
            s1_data   <= 256'd0;
            out_valid <= 1'b0;
            out_data  <= 256'd0;
        end else begin
            s1_valid <= in_valid;
            case (in_codec)
                CODEC_RAW:           s1_data <= in_payload;
                CODEC_ZERO:          s1_data <= dec_zero;
                CODEC_BDI:           s1_data <= dec_bdi;
                CODEC_FP32_EXP:      s1_data <= dec_exp;
                CODEC_FP16_EXP:      s1_data <= dec_exp;
                CODEC_FP32_SHUF_BDI: s1_data <= dec_bdi_unshuf;
                default:             s1_data <= in_payload;
            endcase
            // Stage 2 output register
            out_valid <= s1_valid;
            out_data  <= s1_data;
        end
    end

endmodule
