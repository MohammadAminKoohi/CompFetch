// sdma_congestion_gate.v
// Stateless (0-SRAM) sliding-window page-rate admission gate for inline SDMA.
// Approximates a 100 us window at 1 GHz using 8 sub-window saturating counters
// (12.5 us = 12,500 cycles per bucket). Total state: ~95 flip-flops, 0 SRAM.
//
// Literature Provenance:
//   - Adaptive Inter-GPU Comp. (Tavana et al., IPDPS '19): congestion-gated admission on PCIe links.
//     Ref: docs/references/2019_IPDPS_Adaptive-Data-Compression_Tavana.pdf
//   - Toggle-Aware (Pekhimenko et al., HPCA '16): dynamic compression enable/bypass gating.
//     Ref: docs/references/2016_HPCA_ToggleAwareCompression_Pekhimenko.pdf
//   - HPAC (Ebrahimi et al., MICRO '09): congestion telemetry & coordinated gating.
//     Ref: docs/references/2009_MICRO_CoordinatedPrefetching_Ebrahimi.pdf
`timescale 1ns/1ps

module sdma_congestion_gate #(
    parameter BUCKETS        = 8,
    parameter BUCKET_CYCLES  = 12500, // 12.5 us @ 1 GHz -> 8 * 12.5 us = 100 us
    parameter BUCKET_CNT_W   = 8,     // up to 255 pages per sub-window
    parameter DIV_W          = 14     // ceil(log2(12500)) = 14
) (
    input  wire       clk,
    input  wire       rst_n,
    input  wire       enable,          // 1 = congestion-gated, 0 = always compress
    input  wire [7:0] min_pages,       // threshold (e.g., 4..8 pages / 100 us)
    input  wire       page_start,      // 1-cycle pulse on start of a migrated page
    output wire       gate_open,       // 1 = engage compression, 0 = bypass
    output wire [10:0] window_pages,   // saturating count of pages in last 100 us
    output wire [7:0] congestion_lvl   // clamped 8-bit telemetry (matches 0xe008 style)
);

    reg [DIV_W-1:0]        div_cnt;
    reg [BUCKET_CNT_W-1:0] buckets [0:BUCKETS-1];
    reg [10:0]             total_sum;
    integer i;

    // Combinational sum over all buckets (8 x 8-bit -> 11-bit)
    reg [10:0] sum_comb;
    always @(*) begin
        sum_comb = 11'd0;
        for (i = 0; i < BUCKETS; i = i + 1) begin
            sum_comb = sum_comb + {3'b000, buckets[i]};
        end
    end

    wire tick_rotate = (div_cnt == BUCKET_CYCLES - 1);

    always @(posedge clk or negedge rst_n) begin
        if (!rst_n) begin
            div_cnt   <= {DIV_W{1'b0}};
            total_sum <= 11'd0;
            for (i = 0; i < BUCKETS; i = i + 1) begin
                buckets[i] <= {BUCKET_CNT_W{1'b0}};
            end
        end else begin
            // Sub-window rotation timer
            if (tick_rotate) begin
                div_cnt <= {DIV_W{1'b0}};
                for (i = BUCKETS - 1; i > 0; i = i - 1) begin
                    buckets[i] <= buckets[i-1];
                end
                // Seed new bucket 0 with current-cycle page arrival if simultaneous
                buckets[0] <= page_start ? {{(BUCKET_CNT_W-1){1'b0}}, 1'b1} : {BUCKET_CNT_W{1'b0}};
            end else begin
                div_cnt <= div_cnt + {{(DIV_W-1){1'b0}}, 1'b1};
                if (page_start && (buckets[0] != {BUCKET_CNT_W{1'b1}})) begin
                    buckets[0] <= buckets[0] + {{(BUCKET_CNT_W-1){1'b0}}, 1'b1};
                end
            end
            // Registered total matches current window including incoming pulse
            total_sum <= sum_comb + (page_start ? 11'd1 : 11'd0)
                       - (tick_rotate ? {3'b000, buckets[BUCKETS-1]} : 11'd0);
        end
    end

    // Note: gate reacts immediately on the arriving page pulse that crosses min_pages
    wire [10:0] eff_pages = sum_comb + (page_start ? 11'd1 : 11'd0);
    assign window_pages   = total_sum;
    assign gate_open      = (!enable) || (eff_pages >= {3'b000, min_pages});
    assign congestion_lvl = (eff_pages > 11'd255) ? 8'hff : eff_pages[7:0];

endmodule
