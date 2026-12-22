// sdma_zero_mask.v
// Purely combinational (0-SRAM) 256-bit (8 x 32-bit word) Zero-Mask encoder.
// Header overhead: 1 byte (8-bit mask) when non-all-zero, 0 bytes payload
// (1-byte tag only) when all-zero. Mirrors mgpusim/compression/dma_chunk.go.
`timescale 1ns/1ps

module sdma_zero_mask (
    input  wire [255:0] in_data,
    output wire [7:0]   nz_mask,       // bit i = 1 iff word[i] != 0
    output wire         all_zero,
    output reg  [255:0] packed_payload,// compacted nonzero 32-bit words from LSB
    output wire [5:0]   payload_bytes, // 0..32 bytes
    output wire [5:0]   total_bytes    // 1 byte tag/mask + payload_bytes (1..33)
);

    wire [31:0] w [0:7];
    genvar i;
    generate
        for (i = 0; i < 8; i = i + 1) begin : gen_words
            assign w[i]       = in_data[i*32 +: 32];
            assign nz_mask[i] = (w[i] != 32'd0);
        end
    endgenerate

    assign all_zero = (nz_mask == 8'h00);

    // Combinational prefix-sum compaction (max 8 slots, depth O(log 8))
    reg [3:0] popcnt;
    reg [3:0] slot;
    integer idx;
    always @(*) begin
        packed_payload = 256'd0;
        slot           = 4'd0;
        for (idx = 0; idx < 8; idx = idx + 1) begin
            if (nz_mask[idx]) begin
                packed_payload[slot*32 +: 32] = w[idx];
                slot = slot + 4'd1;
            end
        end
        popcnt = slot;
    end

    assign payload_bytes = {popcnt, 2'b00}; // popcnt * 4
    assign total_bytes   = all_zero ? 6'd1 : (payload_bytes + 6'd1);

endmodule

// Inverse purely combinational Zero-Mask decoder (for round-trip verification)
module sdma_zero_unmask (
    input  wire [7:0]   nz_mask,
    input  wire [255:0] packed_payload,
    output reg  [255:0] out_data
);

    reg [3:0] slot;
    integer idx;
    always @(*) begin
        out_data = 256'd0;
        slot     = 4'd0;
        for (idx = 0; idx < 8; idx = idx + 1) begin
            if (nz_mask[idx]) begin
                out_data[idx*32 +: 32] = packed_payload[slot*32 +: 32];
                slot = slot + 4'd1;
            end
        end
    end

endmodule
