// tb_sdma_filter.v
// Self-checking testbench for sdma_filter_top + sdma_decoder_top.
// Uses shortened CONG_BUCKET_CYCLES=16 for fast cycle-accurate window decay
// testing while exercising the exact same FSM/counter RTL.
`timescale 1ns/1ps

module tb_sdma_filter;

    reg clk = 1'b0;
    always #0.5 clk = ~clk; // 1 GHz (1 ns period)

    reg          rst_n;
    reg          enable;
    reg          flit_gate_en;
    reg          cong_gate_en;
    reg  [7:0]   cong_min_pages;
    reg  [1:0]   codec_mode;
    reg          in_valid, in_sop, in_eop;
    reg  [255:0] in_data;

    wire         enc_valid, enc_sop, enc_eop;
    wire [2:0]   enc_codec;
    wire [5:0]   enc_bytes;
    wire [255:0] enc_payload;
    wire [7:0]   enc_zm_mask;
    wire         enc_zm_all;
    wire [31:0]  enc_bdi_base;
    wire [1:0]   enc_bdi_mode;
    wire [7:0]   enc_fp_ref0, enc_fp_ref1, enc_fp_mask1;
    wire [15:0]  enc_fp_mask0;
    wire         enc_fp_use_b2;
    wire [13:0]  blk_raw_bytes, blk_comp_bytes;
    wire [7:0]   blk_raw_flits, blk_comp_flits;
    wire         blk_flit_bypass, blk_emit_comp;
    wire [1:0]   blk_pte_hint;
    wire         cong_gate_open;
    wire [7:0]   cong_level;

    wire         dec_valid;
    wire [255:0] dec_data;

    // Reference FIFO (simulation-only testbench queue for 5-cycle round-trip)
    reg [255:0] exp_fifo [0:511];
    reg [8:0]   wr_ptr, rd_ptr;
    integer     checks_passed = 0;
    integer     checks_failed = 0;
    integer     beats_in_page;
    integer     i, b;
    reg [31:0]  lfsr;

    // Standalone flit-gate cliff checker wires
    reg  [13:0] fg_raw, fg_comp;
    reg         fg_en, fg_cong;
    wire [7:0]  fg_rfl, fg_cfl;
    wire        fg_byp, fg_emit;
    wire [1:0]  fg_hint;

    sdma_filter_top #(
        .CONG_BUCKETS(8),
        .CONG_BUCKET_CYCLES(16),
        .BYTE_W(14)
    ) dut_enc (
        .clk(clk), .rst_n(rst_n),
        .enable(enable), .flit_gate_en(flit_gate_en),
        .cong_gate_en(cong_gate_en), .cong_min_pages(cong_min_pages),
        .codec_mode(codec_mode),
        .in_valid(in_valid), .in_sop(in_sop), .in_eop(in_eop), .in_data(in_data),
        .out_valid(enc_valid), .out_sop(enc_sop), .out_eop(enc_eop),
        .out_codec(enc_codec), .out_bytes(enc_bytes), .out_payload(enc_payload),
        .out_zero_mask(enc_zm_mask), .out_zero_all(enc_zm_all),
        .out_bdi_base(enc_bdi_base), .out_bdi_mode(enc_bdi_mode),
        .out_fp_ref0(enc_fp_ref0), .out_fp_ref1(enc_fp_ref1),
        .out_fp_mask0(enc_fp_mask0), .out_fp_mask1(enc_fp_mask1),
        .out_fp_use_b2(enc_fp_use_b2),
        .blk_raw_bytes(blk_raw_bytes), .blk_comp_bytes(blk_comp_bytes),
        .blk_raw_flits(blk_raw_flits), .blk_comp_flits(blk_comp_flits),
        .blk_flit_bypass(blk_flit_bypass), .blk_emit_comp(blk_emit_comp),
        .blk_pte_hint(blk_pte_hint),
        .cong_gate_open(cong_gate_open), .cong_level(cong_level)
    );

    sdma_decoder_top dut_dec (
        .clk(clk), .rst_n(rst_n),
        .in_valid(enc_valid), .in_codec(enc_codec), .in_payload(enc_payload),
        .in_zero_mask(enc_zm_mask), .in_zero_all(enc_zm_all),
        .in_bdi_base(enc_bdi_base), .in_bdi_mode(enc_bdi_mode),
        .in_fp_ref0(enc_fp_ref0), .in_fp_ref1(enc_fp_ref1),
        .in_fp_mask0(enc_fp_mask0), .in_fp_mask1(enc_fp_mask1),
        .in_fp_use_b2(enc_fp_use_b2),
        .out_valid(dec_valid), .out_data(dec_data)
    );

    sdma_flit_gate #(.BYTE_W(14)) dut_fg (
        .flit_gate_en(fg_en), .cong_gate_open(fg_cong),
        .raw_bytes(fg_raw), .comp_bytes(fg_comp),
        .raw_flits(fg_rfl), .comp_flits(fg_cfl),
        .flit_bypass(fg_byp), .emit_compressed(fg_emit), .pte_hint(fg_hint)
    );

    // Xorshift32 helper
    function [31:0] next_rand;
        input [31:0] s;
        reg [31:0] x;
        begin
            x = s ^ (s << 13);
            x = x ^ (x >> 17);
            x = x ^ (x << 5);
            next_rand = x;
        end
    endfunction

    // Automatic round-trip checker
    always @(posedge clk) begin
        if (rst_n && in_valid) begin
            exp_fifo[wr_ptr] <= in_data;
            wr_ptr           <= wr_ptr + 9'd1;
        end
        if (rst_n && dec_valid) begin
            if (dec_data !== exp_fifo[rd_ptr]) begin
                $display("FAIL round-trip idx=%0d got=%064x exp=%064x", rd_ptr, dec_data, exp_fifo[rd_ptr]);
                checks_failed = checks_failed + 1;
            end else begin
                checks_passed = checks_passed + 1;
            end
            rd_ptr <= rd_ptr + 9'd1;
        end
    end

    task check_cond;
        input cond;
        input [255:0] label;
        begin
            if (!cond) begin
                $display("FAIL: %0s", label);
                checks_failed = checks_failed + 1;
            end else begin
                $display("PASS: %0s", label);
                checks_passed = checks_passed + 1;
            end
        end
    endtask

    task send_beat;
        input sop, eop;
        input [255:0] data;
        begin
            @(negedge clk);
            in_valid = 1'b1;
            in_sop   = sop;
            in_eop   = eop;
            in_data  = data;
            @(posedge clk);
        end
    endtask

    task idle_cycles;
        input integer n;
        integer k;
        begin
            for (k = 0; k < n; k = k + 1) begin
                @(negedge clk);
                in_valid = 1'b0;
                in_sop   = 1'b0;
                in_eop   = 1'b0;
                @(posedge clk);
            end
        end
    endtask

    integer enc_page_count;
    reg [2:0] last_codec;
    reg [5:0] last_bytes;
    always @(posedge clk) begin
        if (rst_n && enc_valid) begin
            last_codec <= enc_codec;
            last_bytes <= enc_bytes;
        end
    end

    initial begin
        rst_n = 1'b0; enable = 1'b1; flit_gate_en = 1'b1;
        cong_gate_en = 1'b0; cong_min_pages = 8'd4; codec_mode = 2'b00;
        in_valid = 1'b0; in_sop = 1'b0; in_eop = 1'b0; in_data = 256'd0;
        fg_en = 1'b1; fg_cong = 1'b1; fg_raw = 14'd64; fg_comp = 14'd64;
        wr_ptr = 9'd0; rd_ptr = 9'd0; lfsr = 32'hdead_beef;
        idle_cycles(4);
        rst_n = 1'b1;

        // ---------------------------------------------------------------------
        // Test 1: All-zero 64 B cacheline (2 beats -> 2 B comp, 2->1 flits, hint=11)
        // ---------------------------------------------------------------------
        send_beat(1'b1, 1'b0, 256'd0);
        send_beat(1'b0, 1'b1, 256'd0);
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd1) && (enc_bytes == 6'd1) && (blk_raw_bytes == 14'd64) &&
                   (blk_comp_bytes == 14'd2) && (blk_raw_flits == 8'd2) && (blk_comp_flits == 8'd1) &&
                   blk_emit_comp && !blk_flit_bypass && (blk_pte_hint == 2'b11),
                   "T1_all_zero_64B_2B_hint11");
        idle_cycles(4);

        // Test 1b: Single 32 B beat saves 0 PCIe flits (1->1) -> Flit Gate flags bypass!
        send_beat(1'b1, 1'b1, 256'd0);
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd1) && (enc_bytes == 6'd1) && (blk_raw_flits == 8'd1) &&
                   (blk_comp_flits == 8'd1) && blk_flit_bypass && !blk_emit_comp,
                   "T1b_32B_single_beat_flit_bypass");
        idle_cycles(4);

        // ---------------------------------------------------------------------
        // Test 2: Sparse CSR-like beat (2/8 nonzero words -> Zero-Mask, 9 B)
        // ---------------------------------------------------------------------
        send_beat(1'b1, 1'b1, {32'd0, 32'h12345678, 32'd0, 32'd0, 32'd0, 32'h9abcdef0, 32'd0, 32'd0});
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd1) && (enc_bytes == 6'd9),
                   "T2_sparse_zeromask_9B");
        idle_cycles(4);

        // ---------------------------------------------------------------------
        // Test 3: Integer Stencil / BDI-8 (base + narrow signed deltas -> 13 B)
        // ---------------------------------------------------------------------
        send_beat(1'b1, 1'b1, {
            32'h1000_0070, 32'h1000_0065, 32'h1000_0050, 32'h1000_0040,
            32'h1000_0030, 32'h0fff_fff0, 32'h1000_0005, 32'h1000_0000
        });
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd2) && (enc_bytes == 6'd13),
                   "T3_stencil_bdi8_13B");
        idle_cycles(4);

        // ---------------------------------------------------------------------
        // Test 4: Integer BDI-16 (base + 16-bit signed deltas -> 21 B)
        // ---------------------------------------------------------------------
        send_beat(1'b1, 1'b1, {
            32'h2000_4000, 32'h2000_3000, 32'h2000_2000, 32'h1fff_c000,
            32'h1fff_e000, 32'h2000_1000, 32'h2000_0500, 32'h2000_0000
        });
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd2) && (enc_bytes == 6'd21),
                   "T4_stencil_bdi16_21B");
        idle_cycles(4);

        // ---------------------------------------------------------------------
        // Test 5: FP32 clustered exponent 0x3F + random mantissa -> FP32_EXP
        //         (byte[3] identical -> 27 B < 32 B raw!)
        // ---------------------------------------------------------------------
        send_beat(1'b1, 1'b1, {
            {8'h3f, 24'h13a5c7}, {8'h3f, 24'h91b2d3}, {8'h3f, 24'h44e5f6}, {8'h3f, 24'h771122},
            {8'h3f, 24'hcc3344}, {8'h3f, 24'h556677}, {8'h3f, 24'h8899aa}, {8'h3f, 24'h012345}
        });
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd3) && (enc_bytes == 6'd27),
                   "T5_fp32_exp_27B");
        idle_cycles(4);

        // ---------------------------------------------------------------------
        // Test 6: FP32 clustered exponent + high mantissa -> FP32_EXP (21 B!)
        // ---------------------------------------------------------------------
        send_beat(1'b1, 1'b1, {
            {16'h3f80, 16'h11aa}, {16'h3f80, 16'h92bb}, {16'h3f80, 16'h43cc}, {16'h3f80, 16'h74dd},
            {16'h3f80, 16'hc5ee}, {16'h3f80, 16'h56ff}, {16'h3f80, 16'h8701}, {16'h3f80, 16'h0812}
        });
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd3) && (enc_bytes == 6'd21),
                   "T6_fp32_exp_hi_21B");
        idle_cycles(4);

        // ---------------------------------------------------------------------
        // Test 7: BF16 clustered exponent byte 0x3F + random mantissa -> FP16_EXP (20 B!)
        // ---------------------------------------------------------------------
        send_beat(1'b1, 1'b1, {
            {8'h3f, 8'h11}, {8'h3f, 8'h22}, {8'h3f, 8'h33}, {8'h3f, 8'h44},
            {8'h3f, 8'h55}, {8'h3f, 8'h66}, {8'h3f, 8'h77}, {8'h3f, 8'h88},
            {8'h3f, 8'h99}, {8'h3f, 8'haa}, {8'h3f, 8'hbb}, {8'h3f, 8'hcc},
            {8'h3f, 8'hdd}, {8'h3f, 8'hee}, {8'h3f, 8'h01}, {8'h3f, 8'hf0}
        });
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd4) && (enc_bytes == 6'd20),
                   "T7_bf16_exp_20B");
        idle_cycles(4);

        // ---------------------------------------------------------------------
        // Test 8: Incompressible random beat -> RAW (32 B, bypass=1, hint=01)
        // ---------------------------------------------------------------------
        send_beat(1'b1, 1'b1, {
            32'h8f3c_91a7, 32'h12e4_5b09, 32'h7ac1_d42e, 32'he590_23f1,
            32'h34b8_6c7d, 32'h9045_ae12, 32'h51d2_0f8c, 32'hca73_84b6
        });
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd0) && (enc_bytes == 6'd32) && blk_flit_bypass && (blk_pte_hint == 2'b01),
                   "T8_random_raw_bypass_hint01");
        idle_cycles(4);

        // ---------------------------------------------------------------------
        // Test 9: Flit-Boundary Cliff Verification (64 B = 2 flits raw)
        //   raw = 64 -> (64+16+63)>>6 = 2 flits
        //   comp = 45 -> (45+20+63)>>6 = 2 flits -> MUST bypass!
        //   comp = 44 -> (44+20+63)>>6 = 1 flit  -> MUST accept!
        //   comp = 51 -> 80B->71B cliff (structured Zero-Mask) -> MUST bypass!
        // ---------------------------------------------------------------------
        fg_raw = 14'd64; fg_comp = 14'd45; #1;
        check_cond((fg_rfl == 8'd2) && (fg_cfl == 8'd2) && fg_byp && !fg_emit,
                   "T9a_flit_cliff_64B_to_45B_bypass");
        fg_raw = 14'd64; fg_comp = 14'd44; #1;
        check_cond((fg_rfl == 8'd2) && (fg_cfl == 8'd1) && !fg_byp && fg_emit && (fg_hint == 2'b10),
                   "T9b_flit_cliff_64B_to_44B_accept");
        fg_raw = 14'd64; fg_comp = 14'd51; #1;
        check_cond((fg_rfl == 8'd2) && (fg_cfl == 8'd2) && fg_byp && !fg_emit,
                   "T9c_flit_cliff_80B_to_71B_bypass");

        // ---------------------------------------------------------------------
        // Test 10: Full 4,096 B Page Streaming at II = 1 (128 beats, 32 B/cycle)
        //          Mix: 64 zero beats (1B) + 32 BF16 beats (20B) + 32 BDI-8 (13B)
        //          Total comp = 64 + 640 + 416 = 1,120 B (72.7% saved!)
        //          raw_flits = ceil((4096+16)/64) = 65; comp_flits = ceil((1120+20)/64) = 18
        // ---------------------------------------------------------------------
        for (b = 0; b < 128; b = b + 1) begin
            if (b < 64) begin
                send_beat(b == 0, b == 127, 256'd0);
            end else if (b < 96) begin
                send_beat(1'b0, b == 127, {
                    {8'h3f, 8'h11}, {8'h3f, 8'h22}, {8'h3f, 8'h33}, {8'h3f, 8'h44},
                    {8'h3f, 8'h55}, {8'h3f, 8'h66}, {8'h3f, 8'h77}, {8'h3f, 8'h88},
                    {8'h3f, 8'h99}, {8'h3f, 8'haa}, {8'h3f, 8'hbb}, {8'h3f, 8'hcc},
                    {8'h3f, 8'hdd}, {8'h3f, 8'hee}, {8'h3f, 8'h01}, {8'h3f, 8'hf0}
                });
            end else begin
                send_beat(1'b0, b == 127, {
                    32'h1000_0070, 32'h1000_0065, 32'h1000_0050, 32'h1000_0040,
                    32'h1000_0030, 32'h0fff_fff0, 32'h1000_0005, 32'h1000_0000
                });
            end
        end
        // Latency from last beat (sent at cycle N) to out_eop registered = 2 more posedges
        idle_cycles(2);
        #0.1;
        check_cond((blk_raw_bytes == 14'd4096) && (blk_comp_bytes == 14'd1120) &&
                   (blk_raw_flits == 8'd65) && (blk_comp_flits == 8'd18) &&
                   blk_emit_comp && !blk_flit_bypass && (blk_pte_hint == 2'b11),
                   "T10_4KB_page_II1_1120B_18flits");
        idle_cycles(6);

        // ---------------------------------------------------------------------
        // Test 11: Congestion Gate Dynamic Light -> Heavy -> Idle Decay
        // ---------------------------------------------------------------------
        cong_gate_en = 1'b1; cong_min_pages = 8'd4;
        // Wait > 8 * 16 = 128 cycles to guarantee clean window
        idle_cycles(140);
        // Light burst: 3 x 64 B pages (< min_pages=4) -> MUST bypass (codec=RAW, pte_hint=00)
        send_beat(1'b1, 1'b0, 256'd0); send_beat(1'b0, 1'b1, 256'd0);
        send_beat(1'b1, 1'b0, 256'd0); send_beat(1'b0, 1'b1, 256'd0);
        send_beat(1'b1, 1'b0, 256'd0); send_beat(1'b0, 1'b1, 256'd0);
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd0) && (blk_pte_hint == 2'b00),
                   "T11a_cong_light_3pages_bypass");
        // 4th page crosses min_pages=4 -> MUST engage compression (2->1 flits, hint=11)!
        send_beat(1'b1, 1'b0, 256'd0); send_beat(1'b0, 1'b1, 256'd0);
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd1) && (enc_bytes == 6'd1) && blk_emit_comp && (blk_pte_hint == 2'b11),
                   "T11b_cong_4th_page_engages");
        // Idle decay > 128 cycles -> gate closes again
        idle_cycles(140);
        send_beat(1'b1, 1'b0, 256'd0); send_beat(1'b0, 1'b1, 256'd0);
        idle_cycles(2);
        #0.1;
        check_cond((enc_codec == 3'd0) && (blk_pte_hint == 2'b00),
                   "T11c_cong_decay_closes_gate");
        cong_gate_en = 1'b0;
        idle_cycles(6);

        // ---------------------------------------------------------------------
        // Test 12: 200-Beat Randomized Multi-Pattern Fuzzing (bit-exact!)
        // ---------------------------------------------------------------------
        for (i = 0; i < 200; i = i + 1) begin
            lfsr = next_rand(lfsr);
            case (i % 5)
                0: send_beat(1'b1, 1'b1, {lfsr, lfsr+32'd1, lfsr-32'd5, lfsr+32'd12, lfsr-32'd9, lfsr+32'd3, lfsr-32'd2, lfsr});
                1: send_beat(1'b1, 1'b1, {32'd0, lfsr, 32'd0, lfsr ^ 32'hff, 32'd0, 32'd0, lfsr, 32'd0});
                2: send_beat(1'b1, 1'b1, {{8'h3f, lfsr[23:0]}, {8'h3f, ~lfsr[23:0]}, {8'h3f, lfsr[23:0]^24'h55aa11}, {8'h3e, lfsr[23:0]},
                                          {8'h3f, lfsr[23:0]+24'd7}, {8'h3f, lfsr[23:0]^24'h123456}, {8'h40, lfsr[23:0]}, {8'h3f, lfsr[23:0]}});
                3: send_beat(1'b1, 1'b1, {{8'hbf, lfsr[7:0]}, {8'hbf, lfsr[15:8]}, {8'hbf, lfsr[23:16]}, {8'hbf, lfsr[31:24]},
                                          {8'hbf, ~lfsr[7:0]}, {8'hbf, ~lfsr[15:8]}, {8'h3f, lfsr[7:0]}, {8'hbf, lfsr[23:16]^8'h5a},
                                          {8'hbf, lfsr[7:0]+8'd3}, {8'hbf, lfsr[15:8]+8'd9}, {8'hbf, lfsr[23:16]+8'd1}, {8'hbf, lfsr[31:24]+8'd2},
                                          {8'hbf, lfsr[7:0]^8'haa}, {8'hbf, lfsr[15:8]^8'h55}, {8'hbf, lfsr[23:16]^8'hf0}, {8'hbf, lfsr[31:24]^8'h0f}});
                default: send_beat(1'b1, 1'b1, {lfsr, next_rand(lfsr), lfsr^32'ha5a5_5a5a, lfsr+32'h1357_9bdf,
                                                ~lfsr, lfsr^32'hdead_beef, {lfsr[15:0], lfsr[31:16]}, lfsr*32'h0101_0101});
            endcase
        end
        idle_cycles(12);

        $display("============================================================");
        $display("SUMMARY: passed=%0d failed=%0d (round-trip beats checked=%0d)",
                 checks_passed, checks_failed, rd_ptr);
        $display("============================================================");
        if (checks_failed != 0 || wr_ptr != rd_ptr) begin
            $display("OVERALL: FAIL (wr_ptr=%0d rd_ptr=%0d)", wr_ptr, rd_ptr);
            $finish_and_return(1);
        end
        $display("OVERALL: PASS");
        $finish;
    end

endmodule
