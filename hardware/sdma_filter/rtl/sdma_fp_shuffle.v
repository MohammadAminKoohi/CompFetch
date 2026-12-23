// sdma_fp_shuffle.v
// Purely combinational (0-SRAM) exponent-byte-shuffle + exponent-plane
// delta-mask encoder/decoder for 256-bit (32 B/cycle) SDMA beats.
//
// Literature Provenance:
//   - BPC (Kim et al., ISCA '16): byte/bit-plane grouping for floating-point deltas.
//     Ref: docs/references/2016_ISCA_BPC_Kim.pdf
//   - Falcon (Li et al., arXiv '25): FP32/BF16/FP16 exponent separation with noisy mantissas.
//     Ref: docs/references/2025_arXiv_Falcon_Li.pdf
//   - HyComp (Arelakis et al., MICRO '15): data-type-specific hybrid encoding.
//     Ref: docs/references/2015_MICRO_HyComp_Arelakis.pdf
//
// 1. Wire-level permutations (0 logic gates):
//    - FP32 4-lane byte transpose (mirrors mgpusim/compression/fpshuffle.go
//      fpShuffle4; involution so encode == decode).
//    - BF16/FP16 2-byte plane split across 16 halfwords.
// 2. Stateless exponent-plane packer (sdma_exp_plane_enc / _dec):
//    Separates sign+exponent MSBs from noisy mantissa LSBs so clustered-
//    exponent FP32 / BF16 / FP16 tensors compress even with random mantissas!
//    - FP32 mode (1): 8 x 32-bit floats. Checks each byte[3] against ref_exp
//      (word[0][31:24]) and each byte[2] against ref_hi (word[0][23:16]).
//      Emits 1B header (mode/flags) + 1B ref_exp + 8-bit exp_mask + non-match
//      exp bytes + (optional 1B ref_hi + 8-bit hi_mask + non-match hi bytes)
//      + raw lower mantissa bytes.
//    - FP16/BF16 mode (2): 16 x 16-bit floats. Checks each byte[1] against
//      ref_exp (half[0][15:8]). Emits 1B ref_exp + 2B exp_mask + non-match
//      high bytes + 16B raw low bytes.
`timescale 1ns/1ps

module sdma_fp_shuffle (
    input  wire [255:0] in_data,
    input  wire [1:0]   mode,     // 00=bypass, 01=fp32_4lane, 10=bf16_fp16
    input  wire         inverse,  // 0=encode shuffle, 1=decode unshuffle
    output reg  [255:0] out_data
);

    wire [255:0] fp32_shuf;
    wire [255:0] fp16_enc;
    wire [255:0] fp16_dec;

    genvar g, k, i;
    generate
        // FP32 4-lane transpose (two independent 128-bit groups; self-inverse)
        for (g = 0; g < 2; g = g + 1) begin : gen_fp32_grp
            for (k = 0; k < 4; k = k + 1) begin : gen_fp32_byte
                assign fp32_shuf[g*128 + k*32 +  0 +: 8] = in_data[g*128 + 0*32 + k*8 +: 8];
                assign fp32_shuf[g*128 + k*32 +  8 +: 8] = in_data[g*128 + 1*32 + k*8 +: 8];
                assign fp32_shuf[g*128 + k*32 + 16 +: 8] = in_data[g*128 + 2*32 + k*8 +: 8];
                assign fp32_shuf[g*128 + k*32 + 24 +: 8] = in_data[g*128 + 3*32 + k*8 +: 8];
            end
        end

        // BF16 / FP16 byte-plane split across 16 halfwords
        for (i = 0; i < 16; i = i + 1) begin : gen_fp16
            assign fp16_enc[i*8 +: 8]       = in_data[i*16 + 0 +: 8];
            assign fp16_enc[128 + i*8 +: 8] = in_data[i*16 + 8 +: 8];
            assign fp16_dec[i*16 + 0 +: 8]  = in_data[i*8 +: 8];
            assign fp16_dec[i*16 + 8 +: 8]  = in_data[128 + i*8 +: 8];
        end
    endgenerate

    always @(*) begin
        case (mode)
            2'b01:   out_data = fp32_shuf;
            2'b10:   out_data = inverse ? fp16_dec : fp16_enc;
            default: out_data = in_data;
        endcase
    end

endmodule

// Stateless FP32 / BF16 / FP16 exponent-byte-plane encoder (0 SRAM)
module sdma_exp_plane_enc (
    input  wire [255:0] in_data,
    // FP32 exponent/hi-mantissa plane result
    output wire [7:0]   fp32_ref_b3,
    output wire [7:0]   fp32_ref_b2,
    output wire [7:0]   fp32_diff_b3,   // bit i = 1 iff word[i].b3 != ref_b3
    output wire [7:0]   fp32_diff_b2,   // bit i = 1 iff word[i].b2 != ref_b2
    output wire         fp32_use_b2,    // 1 = compress b2 plane too (saves bytes)
    output reg  [255:0] fp32_payload,   // packed non-matching b3, (b2), raw lower bytes
    output wire [5:0]   fp32_total_bytes,
    // BF16 / FP16 high-byte (sign+exp) plane result
    output wire [7:0]   fp16_ref_hi,
    output wire [15:0]  fp16_diff_hi,   // bit i = 1 iff half[i].hi != ref_hi
    output reg  [255:0] fp16_payload,   // packed non-matching hi bytes + 16 raw lo bytes
    output wire [5:0]   fp16_total_bytes
);

    wire [7:0] f32_b3 [0:7];
    wire [7:0] f32_b2 [0:7];
    wire [7:0] f32_b1 [0:7];
    wire [7:0] f32_b0 [0:7];

    assign fp32_ref_b3 = in_data[31:24];
    assign fp32_ref_b2 = in_data[23:16];

    genvar i;
    generate
        for (i = 0; i < 8; i = i + 1) begin : gen_f32
            assign f32_b0[i] = in_data[i*32 +  0 +: 8];
            assign f32_b1[i] = in_data[i*32 +  8 +: 8];
            assign f32_b2[i] = in_data[i*32 + 16 +: 8];
            assign f32_b3[i] = in_data[i*32 + 24 +: 8];
            assign fp32_diff_b3[i] = (f32_b3[i] != fp32_ref_b3);
            assign fp32_diff_b2[i] = (f32_b2[i] != fp32_ref_b2);
        end
    endgenerate

    wire [7:0] f16_hi [0:15];
    wire [7:0] f16_lo [0:15];
    assign fp16_ref_hi = in_data[15:8];

    generate
        for (i = 0; i < 16; i = i + 1) begin : gen_f16
            assign f16_lo[i]       = in_data[i*16 + 0 +: 8];
            assign f16_hi[i]       = in_data[i*16 + 8 +: 8];
            assign fp16_diff_hi[i] = (f16_hi[i] != fp16_ref_hi);
        end
    endgenerate

    // Count differing bytes and pack FP32 payload
    reg [3:0] b3_cnt, b2_cnt;
    reg [5:0] p_idx;
    integer j;
    // b2 plane compression overhead = 1B ref + 1B mask = 2B; saves (8 - b2_cnt) bytes
    assign fp32_use_b2 = (b2_cnt < 4'd6);

    always @(*) begin
        b3_cnt       = 4'd0;
        b2_cnt       = 4'd0;
        p_idx        = 6'd0;
        fp32_payload = 256'd0;
        // Pack non-matching b3 bytes
        for (j = 0; j < 8; j = j + 1) begin
            if (fp32_diff_b3[j]) begin
                fp32_payload[p_idx*8 +: 8] = f32_b3[j];
                p_idx  = p_idx + 6'd1;
                b3_cnt = b3_cnt + 4'd1;
            end
        end
        // Count b2 mismatches
        for (j = 0; j < 8; j = j + 1) begin
            if (fp32_diff_b2[j]) b2_cnt = b2_cnt + 4'd1;
        end
        // Pack b2 plane (either compressed non-matching or raw 8 bytes)
        if (b2_cnt < 4'd6) begin
            for (j = 0; j < 8; j = j + 1) begin
                if (fp32_diff_b2[j]) begin
                    fp32_payload[p_idx*8 +: 8] = f32_b2[j];
                    p_idx = p_idx + 6'd1;
                end
            end
        end else begin
            for (j = 0; j < 8; j = j + 1) begin
                fp32_payload[p_idx*8 +: 8] = f32_b2[j];
                p_idx = p_idx + 6'd1;
            end
        end
        // Pack raw lower 16 mantissa bytes (b1, b0)
        for (j = 0; j < 8; j = j + 1) begin
            fp32_payload[p_idx*8 +: 8] = f32_b1[j];
            p_idx = p_idx + 6'd1;
        end
        for (j = 0; j < 8; j = j + 1) begin
            fp32_payload[p_idx*8 +: 8] = f32_b0[j];
            p_idx = p_idx + 6'd1;
        end
    end

    // FP32 header: 1B tag + 1B ref_b3 + 1B diff_b3 + (if use_b2: 1B ref_b2 + 1B diff_b2)
    // Raw lower bytes = 16B (b1,b0) + (use_b2 ? b2_cnt : 8)
    assign fp32_total_bytes = fp32_use_b2
        ? (6'd21 + {2'b00, b3_cnt} + {2'b00, b2_cnt}) // 5B hdr + 16B lo + b3_cnt + b2_cnt
        : (6'd27 + {2'b00, b3_cnt});                  // 3B hdr + 24B lo + b3_cnt

    // Count differing high bytes and pack BF16/FP16 payload
    reg [4:0] hi_cnt;
    reg [5:0] q_idx;
    always @(*) begin
        hi_cnt       = 5'd0;
        q_idx        = 6'd0;
        fp16_payload = 256'd0;
        for (j = 0; j < 16; j = j + 1) begin
            if (fp16_diff_hi[j]) begin
                fp16_payload[q_idx*8 +: 8] = f16_hi[j];
                q_idx  = q_idx + 6'd1;
                hi_cnt = hi_cnt + 5'd1;
            end
        end
        for (j = 0; j < 16; j = j + 1) begin
            fp16_payload[q_idx*8 +: 8] = f16_lo[j];
            q_idx = q_idx + 6'd1;
        end
    end

    // BF16/FP16 header: 1B tag + 1B ref_hi + 2B diff_hi = 4B + hi_cnt + 16B lo
    assign fp16_total_bytes = 6'd20 + {1'b0, hi_cnt};

endmodule

// Stateless inverse FP32 / BF16 / FP16 exponent-byte-plane decoder (0 SRAM)
module sdma_exp_plane_dec (
    input  wire         is_fp16,
    input  wire [7:0]   fp32_ref_b3,
    input  wire [7:0]   fp32_ref_b2,
    input  wire [7:0]   fp32_diff_b3,
    input  wire [7:0]   fp32_diff_b2,
    input  wire         fp32_use_b2,
    input  wire [255:0] fp32_payload,
    input  wire [7:0]   fp16_ref_hi,
    input  wire [15:0]  fp16_diff_hi,
    input  wire [255:0] fp16_payload,
    output reg  [255:0] out_data
);

    reg [5:0] p_idx, q_idx;
    reg [7:0] b3, b2, b1, b0, hi, lo;
    reg [7:0] b2_arr [0:7];
    reg [7:0] b3_arr [0:7];
    reg [7:0] hi_arr [0:15];
    integer j;

    always @(*) begin
        out_data = 256'd0;
        p_idx    = 6'd0;
        q_idx    = 6'd0;
        if (!is_fp16) begin
            for (j = 0; j < 8; j = j + 1) begin
                if (fp32_diff_b3[j]) begin
                    b3_arr[j] = fp32_payload[p_idx*8 +: 8];
                    p_idx     = p_idx + 6'd1;
                end else begin
                    b3_arr[j] = fp32_ref_b3;
                end
            end
            for (j = 0; j < 8; j = j + 1) begin
                if (fp32_use_b2) begin
                    if (fp32_diff_b2[j]) begin
                        b2_arr[j] = fp32_payload[p_idx*8 +: 8];
                        p_idx     = p_idx + 6'd1;
                    end else begin
                        b2_arr[j] = fp32_ref_b2;
                    end
                end else begin
                    b2_arr[j] = fp32_payload[p_idx*8 +: 8];
                    p_idx     = p_idx + 6'd1;
                end
            end
            for (j = 0; j < 8; j = j + 1) begin
                b1 = fp32_payload[p_idx*8 +: 8];
                p_idx = p_idx + 6'd1;
                out_data[j*32 +  8 +: 8] = b1;
            end
            for (j = 0; j < 8; j = j + 1) begin
                b0 = fp32_payload[p_idx*8 +: 8];
                p_idx = p_idx + 6'd1;
                out_data[j*32 +  0 +: 8] = b0;
                out_data[j*32 + 16 +: 8] = b2_arr[j];
                out_data[j*32 + 24 +: 8] = b3_arr[j];
            end
        end else begin
            for (j = 0; j < 16; j = j + 1) begin
                if (fp16_diff_hi[j]) begin
                    hi_arr[j] = fp16_payload[q_idx*8 +: 8];
                    q_idx     = q_idx + 6'd1;
                end else begin
                    hi_arr[j] = fp16_ref_hi;
                end
            end
            for (j = 0; j < 16; j = j + 1) begin
                lo = fp16_payload[q_idx*8 +: 8];
                q_idx = q_idx + 6'd1;
                out_data[j*16 + 0 +: 8] = lo;
                out_data[j*16 + 8 +: 8] = hi_arr[j];
            end
        end
    end

endmodule
