#define INLINE static inline __attribute__((always_inline))
INLINE uint ld(const __global uchar *p) {uint x;__asm volatile("flat_load_dword %0, %1 glc\n\ts_waitcnt vmcnt(0)":"=v"(x):"v"(p):"memory");return x;}
INLINE void st(__global uchar *p,uint x) {__asm volatile("flat_store_dword %0, %1 glc\n\ts_waitcnt vmcnt(0)"::"v"(p),"v"(x):"memory");}
INLINE uint scalar(uint x) {return __builtin_amdgcn_readfirstlane(x);}
INLINE ulong ld64(const __global uchar *p) {return (ulong)ld(p)|((ulong)ld(p+4)<<32);}
INLINE void pause(void) {__builtin_amdgcn_s_sleep(1);}
INLINE ulong clock_cycles(void) {ulong value;__asm volatile("s_memtime %0\n\ts_waitcnt lgkmcnt(0)":"=s"(value)::"memory");return value;}
INLINE void stamp(__global uchar *p,ulong value) {st(p,(uint)value);st(p+4,(uint)(value>>32));}
#define STRIDE 2112u
#define DEMAND 0xe000u
#define READY 0xe004u
#define TAGS 0xe100u
#define TRACE 0xd000u
#define PHYSICAL_PAGES 0xc000u
#define TEMPLATES 0x9000u

#define PREFETCH_FLAGS 0xe200u
#define STATE 0xe300u
#define MISSES 0u
#define HITS 4u
#define EVICTIONS 8u
#define TRANSFERS 12u
#define ISSUED 16u
#define USEFUL 20u
#define LATE 24u
#define UNUSED 28u
#define PENDING 32u
#define PENDING_PAGE 36u
#define PREVIOUS 40u
#define DELTA 44u
#define CONFIDENCE 48u
#define VICTIM 52u
INLINE uint state(const __global uchar *root,uint field) {return ld(root+STATE+field);}
INLINE void set_state(__global uchar *root,uint field,uint value) {st(root+STATE+field,value);}
INLINE void increment(__global uchar *root,uint field) {set_state(root,field,state(root,field)+1);}
INLINE void wait_page(const __global uchar *root,uint sequence) {while(ld(root+READY)<sequence)pause();}
INLINE uint lookup(const __global uchar *root,uint slots,uint page) {
    for(uint i=0;i<slots;i++)if(ld(root+TAGS+i*4)==page)return i;
    return ~0u;
}
INLINE uint victim(__global uchar *root,uint slots,uint protect) {
    uint slot=state(root,VICTIM);
    if(slot==protect){slot++;if(slot==slots)slot=0;}
    uint next=slot+1;if(next==slots)next=0;
    set_state(root,VICTIM,next);return slot;
}
INLINE void assign_frame(__global uchar *root,uint slot,uint page,uint speculative) {
    if(ld(root+TAGS+slot*4)!=~0u)increment(root,EVICTIONS);
    if(ld(root+PREFETCH_FLAGS+slot*4))increment(root,UNUSED);
    st(root+TAGS+slot*4,page);st(root+PREFETCH_FLAGS+slot*4,speculative);
}
// Replace this policy to try another predictor; only observed page IDs enter it.
// shortcut: one stream and one-page lookahead; extend after measuring this baseline.
INLINE int stride_prediction(__global uchar *root,uint page,uint pages) {
    uint previous=state(root,PREVIOUS),confidence=0;
    int delta=0;
    if(previous!=~0u){
        delta=(int)page-(int)previous;
        if(delta!=0)confidence=delta==(int)state(root,DELTA)?min(state(root,CONFIDENCE)+1,2u):1;
    }
    set_state(root,PREVIOUS,page);set_state(root,DELTA,(uint)delta);set_state(root,CONFIDENCE,confidence);
    int next=(int)page+delta;
    return confidence==2&&next>=0&&next<(int)pages?next:-1;
}
// Every lane participates; 32 lanes write one complete descriptor in parallel.
INLINE uint enqueue_page(__global uchar *source_root,__global uchar *dest_root,
    const __global uchar *backing,__global uchar *frames,uint page,uint slot,uint helpers) {
    uint lane=__builtin_amdgcn_workitem_id_x()&63;
    uint sequence=scalar(state(dest_root,TRANSFERS));
    ulong input=(ulong)backing+(ulong)page*65536;
    ulong input_pa=ld64(source_root+PHYSICAL_PAGES+page*8);
    ulong output=(ulong)frames+(ulong)slot*65536;
    ulong output_pa=ld64(dest_root+PHYSICAL_PAGES+slot*8);
    for(uint w=0;w<4;w++){
        __global uchar *cmd=source_root+w*STRIDE+64+(sequence&15)*128;
        if(lane<32){
            uint value=ld(source_root+TEMPLATES+w*128+lane*4);
            ulong src=input+w*16384,spa=input_pa+w*16384;
            ulong dst=output+w*16384,dpa=output_pa+w*16384;
            if(lane==0)value=sequence*4+w;
            if(lane==2)value=(uint)src;if(lane==3)value=(uint)(src>>32);
            if(lane==16)value=(uint)spa;if(lane==17)value=(uint)(spa>>32);
            if(lane==22)value=(uint)dst;if(lane==23)value=(uint)(dst>>32);
            if(lane==24)value=(uint)dpa;if(lane==25)value=(uint)(dpa>>32);
            if(lane==28)value=(uint)input;if(lane==29)value=(uint)(input>>32);
            st(cmd+lane*4,value);
        }
    }
    sequence++;
    if(lane==0){
        set_state(dest_root,TRANSFERS,sequence);
        if(helpers)for(uint w=0;w<4;w++)st(source_root+w*STRIDE+4,sequence);
        st(source_root+DEMAND,sequence);
    }
    return sequence;
}

// One owning wavefront implements read-only demand paging and optional prefetch.
// The profile allocation stores four charged core-clock samples per demand.
__attribute__((reqd_work_group_size(64,1,1)))
__kernel void paged_consumer(__global uchar *source_root,__global uchar *dest_root,
    const __global uchar *backing,__global uchar *frames,__global uint *results,
    __global uchar *profile,
    uint accesses,uint slots,uint rounds,uint helpers,uint pages,uint prefetch) {
    uint lane=__builtin_amdgcn_workitem_id_x()&63;
    if(lane==0){
        for(uint i=0;i<16;i++)st(dest_root+STATE+i*4,0);
        set_state(dest_root,PREVIOUS,~0u);
        for(uint i=0;i<slots;i++){st(dest_root+TAGS+i*4,~0u);st(dest_root+PREFETCH_FLAGS+i*4,0);}
    }
    for(uint access=0;access<accesses;access++){
        uint page=0,slot=0,missing=0;
        __global uchar *record=profile+access*32;
        if(lane==0){
            stamp(record,clock_cycles());
            page=ld(dest_root+TRACE+access*4);
            uint pending=state(dest_root,PENDING);
            if(pending){
                if(ld(dest_root+READY)<pending&&state(dest_root,PENDING_PAGE)==page)increment(dest_root,LATE);
                wait_page(dest_root,pending);set_state(dest_root,PENDING,0);
            }
            slot=lookup(dest_root,slots,page);
            missing=slot==~0u;
            if(missing){
                increment(dest_root,MISSES);slot=victim(dest_root,slots,~0u);
                assign_frame(dest_root,slot,page,0);
            }else{
                increment(dest_root,HITS);
                if(ld(dest_root+PREFETCH_FLAGS+slot*4)){
                    increment(dest_root,USEFUL);st(dest_root+PREFETCH_FLAGS+slot*4,0);
                }
            }
        }
        page=scalar(page);slot=scalar(slot);missing=scalar(missing);
        if(missing){
            uint sequence=enqueue_page(source_root,dest_root,backing,frames,page,slot,helpers);
            if(lane==0)wait_page(dest_root,sequence);
        }
        int next=-1;uint target=0;
        if(lane==0){
            stamp(record+8,clock_cycles());
            if(prefetch){
                next=stride_prediction(dest_root,page,pages);
                if(next>=0&&access+1<accesses&&lookup(dest_root,slots,(uint)next)==~0u){
                    target=victim(dest_root,slots,slot);
                    assign_frame(dest_root,target,(uint)next,1);increment(dest_root,ISSUED);
                }else next=-1;
            }
        }
        next=(int)scalar((uint)next);target=scalar(target);
        if(next>=0){
            uint sequence=enqueue_page(source_root,dest_root,backing,frames,(uint)next,target,helpers);
            if(lane==0){set_state(dest_root,PENDING,sequence);set_state(dest_root,PENDING_PAGE,(uint)next);}
        }
        if(lane==0)stamp(record+16,clock_cycles());
        uint acc=lane+1;
        for(uint step=0;step<256;step++)acc=((acc<<5)|(acc>>27))+ld(frames+slot*65536+step*256+lane*4);
        for(uint r=0;r<rounds;r++)acc=((acc<<5)|(acc>>27))*1664525u+1013904223u;
        st((__global uchar *)(results+access*64+lane),acc);
        if(lane==0)stamp(record+24,clock_cycles());
    }
    if(lane==0){
        wait_page(dest_root,state(dest_root,TRANSFERS));
        for(uint i=0;i<slots;i++)if(ld(dest_root+PREFETCH_FLAGS+i*4))increment(dest_root,UNUSED);
        set_state(dest_root,PENDING,0);
        st(source_root+DEMAND,state(dest_root,TRANSFERS)|0x80000000u);
    }
}

// Fixed useful work for matched interference controls; both inputs and outputs
// exceed L2 for the memory workload. Ordinary coherent GLC accesses are used.
__kernel void pressure_stream(const __global uchar *input,__global uchar *output,uint steps,uint rounds) {
    uint lane=__builtin_amdgcn_workitem_id_x()&63,wave=(__builtin_amdgcn_workgroup_id_x()*4+(__builtin_amdgcn_workitem_id_x()>>6));
    for(uint r=0;r<rounds;r++)for(uint s=0;s<steps;s++) {
        uint i=(wave*steps+s)*256+lane*4;
        uint x=ld(input+i);
        st(output+i,((x<<1)|(x>>31))^0x9e3779b9u);
    }
}
__kernel void pressure_compute(const __global uchar *input,__global uchar *output,uint steps,uint rounds) {
    uint lane=__builtin_amdgcn_workitem_id_x()&63,wave=(__builtin_amdgcn_workgroup_id_x()*4+(__builtin_amdgcn_workitem_id_x()>>6)),acc=lane+1;
    for(uint s=0;s<steps;s++)acc=((acc<<5)|(acc>>27))^ld(input+(wave*steps+s)*256+lane*4);
    for(uint r=0;r<rounds;r++)acc=((acc<<5)|(acc>>27))*1664525u+1013904223u;
    st(output+(wave*64+lane)*4,acc);
}
