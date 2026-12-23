// sdma_filter_top.v
// 3-stage pipelined stateless inline SDMA compression filter (0 SRAM).
// Sustained throughput: 1 beat/cycle (256 bits = 32 B/cycle = 32 GB/s @ 1 GHz).
//
// Literature Provenance:
//   - HyComp (Arelakis et al., MICRO '15): parallel hybrid codec selector (strictly smallest wins).
//     Ref: docs/references/2015_MICRO_HyComp_Arelakis.pdf
//   - HTC (Renz & Lal, CF '25): 0-SRAM combinational high-throughput simplifications.
//     Ref: docs/references/2025_CF_HighThroughputCompression_Renz.pdf
//   - MAG-Aware (Lal et al., IEEE CAL '20): PCIe flit-aware bypass gating.
//     Ref: docs/references/2020_CAL_MAG-Aware-Compression_Lal.pdf
//   - LIBRA (Huang, Guo & Xu, ISCA '26): closed-loop 2-bit PTE compressibility feedback.
//     Ref: LIBRA.pdf
// Core pipeline latency: 3 cycles (3 ns @ 1 GHz), leaving 12 ns headroom
// inside Track A's 15 ns PMC pipeline latency budget.
//
// Integrated engines (all run in parallel, strictly smallest wins):
//   - Codec 0: RAW bypass (32 B)
//   - Codec 1: Zero-Mask (1..33 B)
//   - Codec 2: BDI-Zero / BDI-8 / BDI-16 (5 / 13 / 21 B)
//   - Codec 3: FP32 Exponent-Byte-Plane (21..35 B)
//   - Codec 4: BF16 / FP16 Exponent-Byte-Plane (20..36 B)
//   - Codec 5: FP32 4-lane byte-shuffle + BDI (wire transpose + BDI)
// Plus:
//   - Sliding-window Congestion Gate (100 us @ 1 GHz, 8 buckets, 0 SRAM)
//   - PCIe 64 B Flit-Aware Bypass Gate (block-level on eop: 64 B or 4,096 B)
//   - 2-bit PTE Compressibility Feedback Hint (for LIBRA cost threshold)
//
// NOTE on 4,096 B whole-page rollback: this core carries 0 SRAM. Block-level
// flit_bypass asserts on `eop` (1-cycle late decision); an SoC wrapper either
// re-streams raw bytes from the existing SDMA source queue/L2 on rare bypass
// events or instantiates an optional 4 KiB staging SRAM (quantified in REPORT.md).
`timescale 1ns/1ps

module sdma_filter_top #(
    parameter CONG_BUCKETS       = 8,
    parameter CONG_BUCKET_CYCLES = 12500,
    parameter BYTE_W             = 14
) (
    input  wire              clk,
    input  wire              rst_n,
    // Configuration CSRs
    input  wire              enable,          // global compression enable
    input  wire              flit_gate_en,    // 1 = bypass unless flits strictly drop
    input  wire              cong_gate_en,    // 1 = congestion-gated admission
    input  wire [7:0]        cong_min_pages,  // threshold (e.g., 4..8 pages / 100 us)
    input  wire [1:0]        codec_mode,      // 00=adaptive, 01=zero, 10=bdi, 11=fp_adaptive
    // Streaming input beat (32 B/cycle, II = 1)
    input  wire              in_valid,
    input  wire              in_sop,          // start of 64 B or 4,096 B block
    input  wire              in_eop,          // end of 64 B or 4,096 B block
    input  wire [255:0]      in_data,
    // Streaming output beat (3-cycle fixed latency, 0 SRAM)
    output reg               out_valid,
    output reg               out_sop,
    output reg               out_eop,
    output reg  [2:0]        out_codec,       // 0=raw,1=zero,2=bdi,3=fp32_exp,4=fp16_exp,5=fp32_shuf_bdi
    output reg  [5:0]        out_bytes,       // compressed beat byte length (1..32)
    output reg  [255:0]      out_payload,     // encoded payload (or raw beat)
    // Per-beat metadata needed by stateless decoder for round-trip verification
    output reg  [7:0]        out_zero_mask,
    output reg               out_zero_all,
    output reg  [31:0]       out_bdi_base,
    output reg  [1:0]        out_bdi_mode,
    output reg  [7:0]        out_fp_ref0,     // fp32_ref_b3 or fp16_ref_hi
    output reg  [7:0]        out_fp_ref1,     // fp32_ref_b2
    output reg  [15:0]       out_fp_mask0,    // {8'b0, fp32_diff_b3} or fp16_diff_hi
    output reg  [7:0]        out_fp_mask1,    // fp32_diff_b2
    output reg               out_fp_use_b2,
    // Block-level Flit Gate & LIBRA 2-bit PTE hint (valid on out_eop)
    output wire [BYTE_W-1:0] blk_raw_bytes,
    output wire [BYTE_W-1:0] blk_comp_bytes,
    output wire [BYTE_W-7:0] blk_raw_flits,
    output wire [BYTE_W-7:0] blk_comp_flits,
    output wire              blk_flit_bypass,
    output wire              blk_emit_comp,
    output wire [1:0]        blk_pte_hint,
    output wire              cong_gate_open,
    output wire [7:0]        cong_level
);

    localparam [2:0] CODEC_RAW           = 3'd0;
    localparam [2:0] CODEC_ZERO          = 3'd1;
    localparam [2:0] CODEC_BDI           = 3'd2;
    localparam [2:0] CODEC_FP32_EXP      = 3'd3;
    localparam [2:0] CODEC_FP16_EXP      = 3'd4;
    localparam [2:0] CODEC_FP32_SHUF_BDI = 3'd5;

    // -------------------------------------------------------------------------
    // Congestion Gate (0 SRAM sliding window)
    // -------------------------------------------------------------------------
    wire gate_open_s0;
    sdma_congestion_gate #(
        .BUCKETS(CONG_BUCKETS),
        .BUCKET_CYCLES(CONG_BUCKET_CYCLES)
    ) u_cong_gate (
        .clk(clk),
        .rst_n(rst_n),
        .enable(cong_gate_en),
        .min_pages(cong_min_pages),
        .page_start(in_valid && in_sop),
        .gate_open(gate_open_s0),
        .window_pages(),
        .congestion_lvl(cong_level)
    );
    assign cong_gate_open = gate_open_s0;

    // -------------------------------------------------------------------------
    // Stage 1: Input capture + gate latch (keeps critical path short @ 1 GHz)
    // -------------------------------------------------------------------------
    reg         s1_valid, s1_sop, s1_eop, s1_admit;
    reg [1:0]   s1_codec_mode;
    reg [255:0] s1_data;
    reg         s1_page_admit_lat;

    wire s0_admit = enable && (in_sop ? gate_open_s0 : s1_page_admit_lat);

    always @(posedge clk or negedge rst_n) begin
        if (!rst_n) begin
            s1_valid          <= 1'b0;
            s1_sop            <= 1'b0;
            s1_eop            <= 1'b0;
            s1_admit          <= 1'b0;
            s1_page_admit_lat <= 1'b0;
            s1_codec_mode     <= 2'b00;
            s1_data           <= 256'd0;
        end else begin
            s1_valid      <= in_valid;
            s1_sop        <= in_sop;
            s1_eop        <= in_eop;
            s1_codec_mode <= codec_mode;
            s1_data       <= in_data;
            if (in_valid && in_sop) begin
                s1_page_admit_lat <= gate_open_s0;
                s1_admit          <= enable && gate_open_s0;
            end else begin
                s1_admit          <= enable && s1_page_admit_lat;
            end
        end
    end

    // -------------------------------------------------------------------------
    // Stage 2 (comb between s1 and s2 regs): Parallel Codec Engines
    // -------------------------------------------------------------------------
    // 2a. Zero-Mask
    wire [7:0]   zm_mask;
    wire         zm_all_zero;
    wire [255:0] zm_payload;
    wire [5:0]   zm_bytes;
    sdma_zero_mask u_zero (
        .in_data(s1_data),
        .nz_mask(zm_mask),
        .all_zero(zm_all_zero),
        .packed_payload(zm_payload),
        .payload_bytes(),
        .total_bytes(zm_bytes)
    );

    // 2b. Raw BDI
    wire [31:0]  bdi_base;
    wire [1:0]   bdi_mode;
    wire         bdi_comp;
    wire [159:0] bdi_deltas;
    wire [5:0]   bdi_bytes;
    sdma_bdi_enc u_bdi (
        .in_data(s1_data),
        .base_word(bdi_base),
        .bdi_mode(bdi_mode),
        .compressible(bdi_comp),
        .packed_deltas(bdi_deltas),
        .total_bytes(bdi_bytes)
    );

    // 2c. FP32 4-lane wire transpose + BDI (exact match to Go fpShuffle4)
    wire [255:0] fp32_shuf_data;
    sdma_fp_shuffle u_shuf_fp32 (
        .in_data(s1_data),
        .mode(2'b01),
        .inverse(1'b0),
        .out_data(fp32_shuf_data)
    );

    wire [31:0]  sbdi_base;
    wire [1:0]   sbdi_mode;
    wire         sbdi_comp;
    wire [159:0] sbdi_deltas;
    wire [5:0]   sbdi_bytes;
    sdma_bdi_enc u_shuf_bdi (
        .in_data(fp32_shuf_data),
        .base_word(sbdi_base),
        .bdi_mode(sbdi_mode),
        .compressible(sbdi_comp),
        .packed_deltas(sbdi_deltas),
        .total_bytes(sbdi_bytes)
    );

    // 2d. Stateless FP32 / BF16 / FP16 Exponent-Byte-Plane compressor
    wire [7:0]   fp32_ref_b3, fp32_ref_b2, fp32_diff_b3, fp32_diff_b2;
    wire         fp32_use_b2;
    wire [255:0] fp32_exp_pay;
    wire [5:0]   fp32_exp_bytes;
    wire [7:0]   fp16_ref_hi;
    wire [15:0]  fp16_diff_hi;
    wire [255:0] fp16_exp_pay;
    wire [5:0]   fp16_exp_bytes;
    sdma_exp_plane_enc u_exp_plane (
        .in_data(s1_data),
        .fp32_ref_b3(fp32_ref_b3),
        .fp32_ref_b2(fp32_ref_b2),
        .fp32_diff_b3(fp32_diff_b3),
        .fp32_diff_b2(fp32_diff_b2),
        .fp32_use_b2(fp32_use_b2),
        .fp32_payload(fp32_exp_pay),
        .fp32_total_bytes(fp32_exp_bytes),
        .fp16_ref_hi(fp16_ref_hi),
        .fp16_diff_hi(fp16_diff_hi),
        .fp16_payload(fp16_exp_pay),
        .fp16_total_bytes(fp16_exp_bytes)
    );

    // Minimum-size codec selection (strictly < 32 B to beat raw)
    reg [2:0]   best_codec;
    reg [5:0]   best_bytes;
    reg [255:0] best_payload;

    wire allow_zero = (s1_codec_mode == 2'b00) || (s1_codec_mode == 2'b01) || (s1_codec_mode == 2'b11);
    wire allow_bdi  = (s1_codec_mode == 2'b00) || (s1_codec_mode == 2'b10) || (s1_codec_mode == 2'b11);
    wire allow_fp   = (s1_codec_mode == 2'b00) || (s1_codec_mode == 2'b11);

    always @(*) begin
        best_codec   = CODEC_RAW;
        best_bytes   = 6'd32;
        best_payload = s1_data;
        if (s1_admit) begin
            if (allow_zero && (zm_bytes < best_bytes)) begin
                best_codec   = CODEC_ZERO;
                best_bytes   = zm_bytes;
                best_payload = zm_payload;
            end
            if (allow_bdi && bdi_comp && (bdi_bytes < best_bytes)) begin
                best_codec   = CODEC_BDI;
                best_bytes   = bdi_bytes;
                best_payload = {96'd0, bdi_deltas};
            end
            if (allow_fp && sbdi_comp && (sbdi_bytes < best_bytes)) begin
                best_codec   = CODEC_FP32_SHUF_BDI;
                best_bytes   = sbdi_bytes;
                best_payload = {96'd0, sbdi_deltas};
            end
            if (allow_fp && (fp32_exp_bytes < best_bytes)) begin
                best_codec   = CODEC_FP32_EXP;
                best_bytes   = fp32_exp_bytes;
                best_payload = fp32_exp_pay;
            end
            if (allow_fp && (fp16_exp_bytes < best_bytes)) begin
                best_codec   = CODEC_FP16_EXP;
                best_bytes   = fp16_exp_bytes;
                best_payload = fp16_exp_pay;
            end
        end
    end

    // Stage 2 pipeline registers
    reg         s2_valid, s2_sop, s2_eop, s2_admit;
    reg [2:0]   s2_codec;
    reg [5:0]   s2_bytes;
    reg [255:0] s2_payload;
    reg [7:0]   s2_zm_mask;
    reg         s2_zm_all;
    reg [31:0]  s2_bdi_base;
    reg [1:0]   s2_bdi_mode;
    reg [7:0]   s2_fp_ref0, s2_fp_ref1, s2_fp_mask1;
    reg [15:0]  s2_fp_mask0;
    reg         s2_fp_use_b2;

    always @(posedge clk or negedge rst_n) begin
        if (!rst_n) begin
            s2_valid     <= 1'b0;
            s2_sop       <= 1'b0;
            s2_eop       <= 1'b0;
            s2_admit     <= 1'b0;
            s2_codec     <= CODEC_RAW;
            s2_bytes     <= 6'd32;
            s2_payload   <= 256'd0;
            s2_zm_mask   <= 8'd0;
            s2_zm_all    <= 1'b0;
            s2_bdi_base  <= 32'd0;
            s2_bdi_mode  <= 2'd0;
            s2_fp_ref0   <= 8'd0;
            s2_fp_ref1   <= 8'd0;
            s2_fp_mask0  <= 16'd0;
            s2_fp_mask1  <= 8'd0;
            s2_fp_use_b2 <= 1'b0;
        end else begin
            s2_valid     <= s1_valid;
            s2_sop       <= s1_sop;
            s2_eop       <= s1_eop;
            s2_admit     <= s1_admit;
            s2_codec     <= best_codec;
            s2_bytes     <= best_bytes;
            s2_payload   <= best_payload;
            s2_zm_mask   <= zm_mask;
            s2_zm_all    <= zm_all_zero;
            s2_bdi_base  <= (best_codec == CODEC_FP32_SHUF_BDI) ? sbdi_base : bdi_base;
            s2_bdi_mode  <= (best_codec == CODEC_FP32_SHUF_BDI) ? sbdi_mode : bdi_mode;
            s2_fp_ref0   <= (best_codec == CODEC_FP16_EXP) ? fp16_ref_hi : fp32_ref_b3;
            s2_fp_ref1   <= fp32_ref_b2;
            s2_fp_mask0  <= (best_codec == CODEC_FP16_EXP) ? fp16_diff_hi : {8'd0, fp32_diff_b3};
            s2_fp_mask1  <= fp32_diff_b2;
            s2_fp_use_b2 <= fp32_use_b2;
        end
    end

    // -------------------------------------------------------------------------
    // Stage 3: Output register + running block-level byte accumulator & Flit Gate
    // -------------------------------------------------------------------------
    reg [BYTE_W-1:0] acc_raw_bytes;
    reg [BYTE_W-1:0] acc_comp_bytes;
    reg              acc_admit;

    wire [BYTE_W-1:0] next_raw_bytes  = (s2_sop ? {BYTE_W{1'b0}} : acc_raw_bytes)  + {{(BYTE_W-6){1'b0}}, 6'd32};
    wire [BYTE_W-1:0] next_comp_bytes = (s2_sop ? {BYTE_W{1'b0}} : acc_comp_bytes) + {{(BYTE_W-6){1'b0}}, s2_bytes};

    always @(posedge clk or negedge rst_n) begin
        if (!rst_n) begin
            out_valid      <= 1'b0;
            out_sop        <= 1'b0;
            out_eop        <= 1'b0;
            out_codec      <= CODEC_RAW;
            out_bytes      <= 6'd32;
            out_payload    <= 256'd0;
            out_zero_mask  <= 8'd0;
            out_zero_all   <= 1'b0;
            out_bdi_base   <= 32'd0;
            out_bdi_mode   <= 2'd0;
            out_fp_ref0    <= 8'd0;
            out_fp_ref1    <= 8'd0;
            out_fp_mask0   <= 16'd0;
            out_fp_mask1   <= 8'd0;
            out_fp_use_b2  <= 1'b0;
            acc_raw_bytes  <= {BYTE_W{1'b0}};
            acc_comp_bytes <= {BYTE_W{1'b0}};
            acc_admit      <= 1'b0;
        end else begin
            out_valid     <= s2_valid;
            out_sop       <= s2_sop;
            out_eop       <= s2_eop;
            out_codec     <= s2_codec;
            out_bytes     <= s2_bytes;
            out_payload   <= s2_payload;
            out_zero_mask <= s2_zm_mask;
            out_zero_all  <= s2_zm_all;
            out_bdi_base  <= s2_bdi_base;
            out_bdi_mode  <= s2_bdi_mode;
            out_fp_ref0   <= s2_fp_ref0;
            out_fp_ref1   <= s2_fp_ref1;
            out_fp_mask0  <= s2_fp_mask0;
            out_fp_mask1  <= s2_fp_mask1;
            out_fp_use_b2 <= s2_fp_use_b2;
            if (s2_valid) begin
                acc_raw_bytes  <= next_raw_bytes;
                acc_comp_bytes <= next_comp_bytes;
                if (s2_sop) acc_admit <= s2_admit;
            end
        end
    end

    assign blk_raw_bytes  = acc_raw_bytes;
    assign blk_comp_bytes = acc_comp_bytes;

    sdma_flit_gate #(
        .BYTE_W(BYTE_W)
    ) u_flit_gate (
        .flit_gate_en(flit_gate_en),
        .cong_gate_open(acc_admit),
        .raw_bytes(acc_raw_bytes),
        .comp_bytes(acc_comp_bytes),
        .raw_flits(blk_raw_flits),
        .comp_flits(blk_comp_flits),
        .flit_bypass(blk_flit_bypass),
        .emit_compressed(blk_emit_comp),
        .pte_hint(blk_pte_hint)
    );

endmodule
