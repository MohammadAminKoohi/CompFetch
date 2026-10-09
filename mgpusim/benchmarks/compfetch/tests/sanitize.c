// Compile with clang -O1 -g -fsanitize=address,undefined tests/sanitize.c -o /tmp/cf-sanitize
#include "native.c"
#include <assert.h>
#include <stdlib.h>
#include <string.h>
#include <stdio.h>
typedef void (*kernel_fn)(const uchar *, uchar *, const uint *, uint *, uint *, uint *, uint, uint,
                          uint, uint);
#define PAIR(n) {n##_compress, n##_decompress}
static kernel_fn codecs[][2] = {PAIR(raw),    PAIR(bdi),    PAIR(bpc),      PAIR(fpc),
                                PAIR(cpackz), PAIR(rle),    PAIR(delta),    PAIR(cascaded),
                                PAIR(lz4),    PAIR(snappy), PAIR(gdeflate), PAIR(bitshuffle_lz4)};
static uint seed = 42;
static uint random_word(void) {
    seed ^= seed << 13;
    seed ^= seed >> 17;
    seed ^= seed << 5;
    return seed;
}
int main(void) {
    const uint scratch_bytes = 65536 + 8 * 65536, capacity = 2 * 65536 + 1024;
    uint *workspace = malloc(scratch_bytes);
    uchar *packed = malloc(capacity);
    for (uint size = 0; size <= 65536;
         size = size < 128 ? size + 1 : (size < 65536 ? 65536 : 65537)) {
        uint stride = (size + 7) & ~3u;
        uchar *src = malloc(stride), *dst = malloc(stride);
        for (uint pattern = 0; pattern < 3; pattern++) {
            for (uint i = 0; i < size; i++)
                src[i] = pattern == 0 ? 0 : (pattern == 1 ? (uchar)random_word() : (uchar)(i / 7));
            for (uint codec = 0; codec < 12; codec++) {
                uint encoded = 0, decoded = 0, status = 0;
                codecs[codec][0](src, packed, &size, &encoded, &status, workspace, stride, capacity,
                                 scratch_bytes, 1);
                assert(!status && encoded <= capacity);
                codecs[codec][1](packed, dst, &encoded, &decoded, &status, workspace, capacity,
                                 stride, scratch_bytes, 1);
                assert(!status && decoded == size && !memcmp(src, dst, size));
            }
        }
        free(src);
        free(dst);
    }
    for (uint trial = 0; trial < 1000; trial++) {
        uint size = random_word() % 512, bytes = (size + 7) & ~3u;
        uchar *src = malloc(bytes), dst[256];
        for (uint i = 0; i < size; i++)
            src[i] = (uchar)random_word();
        for (uint codec = 1; codec < 12; codec++) {
            uint decoded = 0, status = 0;
            codecs[codec][1](src, dst, &size, &decoded, &status, workspace, bytes, 256,
                             scratch_bytes, 1);
            assert(decoded <= 256);
        }
        free(src);
    }
    free(workspace);
    free(packed);
    puts("ASan/UBSan: all codec round trips and malformed inputs passed");
}
