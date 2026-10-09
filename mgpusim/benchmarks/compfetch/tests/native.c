// Compile the SAME OpenCL scalar algorithm source for fast host-side tests.
// GPU correctness is tested separately by executing the generated HSACO.
#include <stdint.h>
#include <stddef.h>
typedef uint8_t uchar;
typedef uint16_t ushort;
typedef uint32_t uint;
typedef uint64_t ulong;
#define __global
#define __constant const
#define __kernel
#define CLK_GLOBAL_MEM_FENCE 1
#define mem_fence(flags) ((void)(flags))
static size_t cf_test_id;
static size_t get_global_id(uint dim) {
    (void)dim;
    return cf_test_id;
}
#include "../kernels/codecs.cl"
void cf_set_id(size_t id) { cf_test_id = id; }
