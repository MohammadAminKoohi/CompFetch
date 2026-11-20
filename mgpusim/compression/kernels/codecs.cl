// gfx803 wave64 kernels. One 256-work-item team owns one contiguous 64 KiB page.
// All global data accesses explicitly carry glc+slc; LDS shuffles allocate no LDS.
#define INLINE static inline __attribute__((always_inline))
#define STRIDE 32768u
INLINE uint ld(const __global uchar *p) { uint x; __asm volatile("flat_load_dword %0, %1 glc slc\n\ts_waitcnt vmcnt(0)" : "=v"(x) : "v"(p) : "memory"); return x; }
INLINE uint ldb(const __global uchar *p) { uint x; __asm volatile("flat_load_ubyte %0, %1 glc slc\n\ts_waitcnt vmcnt(0)" : "=v"(x) : "v"(p) : "memory"); return x; }
INLINE void st(__global uchar *p, uint x) { __asm volatile("flat_store_dword %0, %1 glc slc\n\ts_waitcnt vmcnt(0)" :: "v"(p),"v"(x) : "memory"); }
INLINE void stb(__global uchar *p, uint x) { __asm volatile("flat_store_byte %0, %1 glc slc\n\ts_waitcnt vmcnt(0)" :: "v"(p),"v"(x) : "memory"); }
INLINE uint get(const __global uchar *p, uint n) { uint v=0; for(uint i=0;i<n;i++) v |= ldb(p+i)<<(i*8); return v; }
INLINE void put(__global uchar *p, uint v, uint n) { for(uint i=0;i<n;i++) stb(p+i,v>>(i*8)); }
INLINE ulong ballot(uint pred) { ulong mask; __asm("v_cmp_ne_u32_e64 %0, 0, %1" : "=s"(mask) : "v"(pred)); return mask; }
INLINE uint pop(ulong mask) { uint n; __asm("s_bcnt1_i32_b64 %0, %1" : "=s"(n) : "s"(mask) : "scc"); return n; }
INLINE uint first(ulong mask) { uint n; __asm("s_ff1_i32_b64 %0, %1" : "=s"(n) : "s"(mask) : "scc"); return n; }
INLINE uint rank(ulong mask) { return __builtin_amdgcn_mbcnt_hi((uint)(mask>>32),__builtin_amdgcn_mbcnt_lo((uint)mask,0)); }
INLINE uint shuffle(uint v,uint lane) { return __builtin_amdgcn_ds_bpermute(lane*4,v); }
INLINE uint leading(uint v) { uint n; __asm("v_ffbh_i32 %0, %1" : "=v"(n) : "v"(v)); return n; }
INLINE uint leading_u(uint v) { uint n; __asm("v_ffbh_u32 %0, %1" : "=v"(n) : "v"(v)); return n; }
INLINE uint scalar(uint v) { return __builtin_amdgcn_readfirstlane(v); }
INLINE uint byteat(uint word,uint pos) { return shuffle(word,(pos>>2)&63) >> ((pos&3)*8) & 255; }

// Exactly 16 active lanes load one 64 B line per sub-page. Only the requested
// 256 bytes are touched before the compression continuation proceeds.
INLINE uint sample(const __global uchar *src,__global uint *metrics,uint lane) {
    uint word=0; if(lane<16) word=ld(src+lane*4);
    uint prev=shuffle(word,(lane-1)&63), delta=word-prev;
    uint overflow=((word^prev)&(word^delta))>>31;
    uint z=pop(ballot(lane<16 && word==0));
    uint d=pop(ballot(lane>0 && lane<16 && !overflow && leading(delta)>=17));
    uint e=pop(ballot(lane>0 && lane<16 && word!=0 && leading_u((word^prev)<<1)>=6));
    if(lane==0) { st((__global uchar *)metrics,z);st((__global uchar *)(metrics+1),d);st((__global uchar *)(metrics+2),e); }
    return word;
}
__kernel void tier2_sample(const __global uchar *src,__global uint *metrics) {
    uint wave=get_global_id(0)>>6,lane=get_local_id(0)&63;
    sample(src+wave*16384,metrics+wave*3,lane);
}

INLINE uint zero_block(uint word,__global uchar *dst,uint ptr,uint lane) {
    ulong mask=ballot(word!=0); uint offset=rank(mask), n=pop(mask);
    if(lane==0) {st(dst+ptr,(uint)mask);st(dst+ptr+4,(uint)(mask>>32));}
    if(word!=0) st(dst+ptr+8+offset*4,word);
    return ptr+8+n*4;
}
INLINE uint bdi_block(uint word,__global uchar *dst,uint ptr,uint lane) {
    ulong mask=ballot(word!=0); uint base=shuffle(word,first(mask)&63),delta=word-base;
    uint overflow=((word^base)&(word^delta))>>31;
    uint signs=word==0 ? 0xffffffffu : (overflow ? 0 : leading(delta));
    // Adjacent lanes cooperate on the width vote; implicit-zero lanes contribute
    // an identity value. Swizzle stays within each half-wavefront.
    signs=min(signs,(uint)__builtin_amdgcn_ds_swizzle(signs,0x041f));
    uint w=ballot(word!=0 && (overflow || signs<25))==0 ? 1 : (ballot(word!=0 && (overflow || signs<17))==0 ? 2 : 4);
    uint offset=rank(mask),n=pop(mask);
    if(lane==0) {stb(dst+ptr,w);put(dst+ptr+1,base,4);put(dst+ptr+5,(uint)mask,4);put(dst+ptr+9,(uint)(mask>>32),4);}
    // Dense narrow blocks pack adjacent lanes into dwords with XOR-1/XOR-2
    // swizzles. Byte stores carry those dwords across the unaligned 13-byte
    // header safely. Sparse blocks retain ballot-ranked scatter compaction.
    if(mask==~(ulong)0 && w<4) {
        uint part=delta&(w==1?255u:65535u);
        uint pair=part|((uint)__builtin_amdgcn_ds_swizzle(part,0x041f)<<(w*8));
        if(w==1) {uint packed=pair|((uint)__builtin_amdgcn_ds_swizzle(pair,0x081f)<<16);if((lane&3)==0) put(dst+ptr+13+lane,packed,4);}
        else if((lane&1)==0) put(dst+ptr+13+lane*2,pair,4);
    } else if(word!=0) put(dst+ptr+13+offset*w,delta,w);
    return ptr+13+n*w;
}
INLINE uint transpose(uint word,uint lane) {
    uint plane=0,b=lane&31;
    for(uint p=0;p<32;p++) {ulong vote=ballot((word>>p)&1);if(p==b) plane=(uint)(vote>>(lane>=32?32:0));}
    return plane;
}
INLINE uint bpc_block(uint word,__global uchar *dst,uint ptr,uint lane) {
    uint b=lane&31,rot=(word<<1)|(word>>31),plane=transpose(rot,lane);
    uint neighbor=shuffle(plane,lane+1),x=plane;
    if(b>=1 && b<=30) x^=neighbor;
    ulong nz=ballot(x!=0);uint countlo=pop((ulong)(uint)nz),count=pop(nz),idx=rank(nz);
    if(lane==0) st(dst+ptr,~(uint)nz);
    if(lane==32) st(dst+ptr+4+countlo*4,~(uint)(nz>>32));
    if(x!=0) st(dst+ptr+4+idx*4+(lane>=32?4:0),x);
    return ptr+8+count*4;
}

#define COMPRESS(NAME,BLOCK) \
__kernel void NAME(const __global uchar *input,__global uchar *output,__global uint *sizes,__global uint *metrics) { \
 uint wave=get_global_id(0)>>6,lane=get_local_id(0)&63; const __global uchar *src=input+wave*16384; __global uchar *dst=output+wave*STRIDE; \
 uint word=sample(src,metrics+wave*3,lane); if(lane>=16) word=ld(src+lane*4); uint ptr=BLOCK(word,dst,0,lane); \
 for(uint step=1;step<64;step++) {word=ld(src+step*256+lane*4);ptr=BLOCK(word,dst,ptr,lane);} \
 if(lane==0) st((__global uchar *)(sizes+wave),ptr); }
COMPRESS(zero_compress,zero_block)
COMPRESS(bdi_compress,bdi_block)
COMPRESS(bpc_compress,bpc_block)

__kernel void zero_decompress(const __global uchar *input,__global uchar *output,const __global uint *sizes) {
    uint wave=get_global_id(0)>>6,lane=get_local_id(0)&63,ptr=0;const __global uchar *src=input+wave*STRIDE;
    for(uint step=0;step<64;step++) {
        uint lo=ld(src+ptr),hi=ld(src+ptr+4);ulong mask=(ulong)scalar(lo)|((ulong)scalar(hi)<<32);
        uint idx=rank(mask),word=0;if((mask>>lane)&1) word=ld(src+ptr+8+idx*4);
        st(output+wave*16384+step*256+lane*4,word);ptr+=8+pop(mask)*4;
    }
}
__kernel void bdi_decompress(const __global uchar *input,__global uchar *output,const __global uint *sizes) {
    uint wave=get_global_id(0)>>6,lane=get_local_id(0)&63,ptr=0;const __global uchar *src=input+wave*STRIDE;
    for(uint step=0;step<64;step++) {
        uint w=scalar(ldb(src+ptr)),base=scalar(get(src+ptr+1,4));ulong mask=(ulong)scalar(get(src+ptr+5,4))|((ulong)scalar(get(src+ptr+9,4))<<32);
        uint idx=rank(mask),word=0;if((mask>>lane)&1) {uint raw=get(src+ptr+13+idx*w,w);int delta=(int)raw;if(w==1) delta=(int)(raw<<24)>>24;else if(w==2) delta=(int)(raw<<16)>>16;word=base+(uint)delta;}
        st(output+wave*16384+step*256+lane*4,word);ptr+=13+pop(mask)*w;
    }
}
__kernel void bpc_decompress(const __global uchar *input,__global uchar *output,const __global uint *sizes) {
    uint wave=get_global_id(0)>>6,lane=get_local_id(0)&63,ptr=0,b=lane&31;const __global uchar *src=input+wave*STRIDE;
    for(uint step=0;step<64;step++) {
        uint low=scalar(ld(src+ptr)),clo=32-pop((ulong)low),high=scalar(ld(src+ptr+4+clo*4));ulong mask=(ulong)~low|((ulong)~high<<32);
        uint idx=rank(mask),plane=0;if((mask>>lane)&1) plane=ld(src+ptr+4+idx*4+(lane>=32?4:0));
        for(uint stride=1;stride<32;stride*=2) {uint next=shuffle(plane,lane+stride);if(b>=1 && b+stride<32) plane^=next;}
        uint rot=transpose(plane,lane),word=(rot>>1)|(rot<<31);
        st(output+wave*16384+step*256+lane*4,word);ptr+=8+(64-pop((ulong)low)-pop((ulong)high))*4;
    }
}

// LZ4 minis are independently decodable raw LZ4 blocks with a 64*u16 length
// directory. Matches are word aligned; the dictionary is 1024 packed u16s.
// Serialized dictionary commits deterministically resolve same-hash collisions.
// Candidate match extension, winner reduction, and literal/match copy use all lanes.
__kernel void lz4_compress(const __global uchar *input,__global uchar *output,__global uint *sizes,__global uint *metrics) {
    __local uint packed_hash[4*512];
    uint wave=get_global_id(0)>>6,lane=get_local_id(0)&63,localwave=get_local_id(0)>>6;
    __local volatile uint *table=packed_hash+localwave*512;
    for(uint i=lane;i<512;i+=64) table[i]=0xffffffff;
    const __global uchar *src=input+wave*16384;__global uchar *dst=output+wave*STRIDE;
    uint word=sample(src,metrics+wave*3,lane);if(lane>=16) word=ld(src+lane*4);uint ptr=128;
    for(uint step=0;step<64;step++) {
        if(step) word=ld(src+step*256+lane*4);
        uint hash=(word*2654435761u)>>22,ref=65535,pos=step*256+lane*4;
        for(uint owner=0;owner<64;owner++) {if(lane==owner) {uint pair=table[hash>>1],shift=(hash&1)*16;ref=(pair>>shift)&65535;table[hash>>1]=(pair&~(65535u<<shift))|(pos<<shift);} }
        uint r=(ref-step*256)/4,valid=ref>=step*256 && ref<pos && lane<=61;
        uint prev=shuffle(word,r),length=valid && prev==word ? 4 : 0,live=length!=0;
        for(uint j=1;j<63;j++) {uint a=shuffle(word,lane+j),v=shuffle(word,r+j);uint ok=live && (lane+j)*4<=244 && a==v;if(ok) length+=4;live=ok;}
        uint best=length;
        for(uint stride=1;stride<64;stride*=2) {uint other=shuffle(best,lane^stride);best=max(best,other);}
        ulong winners=ballot(best>=4 && length==best);uint winner=first(winners),has=winners!=0;
        uint lit=has?winner*4:256,match=has?scalar(shuffle(length,winner&63)):0,offset=has?lit-(scalar(shuffle(ref,winner&63))-step*256):0;
        uint extlit=lit>=15 ? 1 : 0,extmatch=match>=19 ? 1 : 0,tail=has?256-lit-match:0;
        uint block=1+extlit+lit+(has?2+extmatch+1+(tail>=15?1:0)+tail:0);
        if(lane==0) {put(dst+step*2,block,2);stb(dst+ptr,(min(lit,15u)<<4)|(has?min(match-4,15u):0));if(extlit) stb(dst+ptr+1,lit-15);}
        uint literalStart=ptr+1+extlit;
        for(uint j=0;j<4;j++) {uint at=lane+j*64,v=byteat(word,at);if(at<lit) stb(dst+literalStart+at,v);}
        uint after=literalStart+lit;
        if(has) {
            if(lane==0) {put(dst+after,offset,2);if(extmatch) stb(dst+after+2,match-19);stb(dst+after+2+extmatch,min(tail,15u)<<4);if(tail>=15) stb(dst+after+3+extmatch,tail-15);}
            uint tailStart=after+3+extmatch+(tail>=15?1:0);
            for(uint j=0;j<4;j++) {uint at=lane+j*64,v=byteat(word,lit+match+at);if(at<tail) stb(dst+tailStart+at,v);}
        }
        ptr+=block;
    }
    if(lane==0) st((__global uchar *)(sizes+wave),ptr);
}
__kernel void lz4_decompress(const __global uchar *input,__global uchar *output,const __global uint *sizes) {
    __local uint history[4*64];uint wave=get_global_id(0)>>6,lane=get_local_id(0)&63,localwave=get_local_id(0)>>6,ptr=128;
    __local volatile uint *hist=history+localwave*64;const __global uchar *src=input+wave*STRIDE;
    for(uint step=0;step<64;step++) {
        uint n=scalar(get(src+step*2,2)),token=scalar(ldb(src+ptr)),lit=token>>4,p=ptr+1;
        if(lit==15) {lit+=scalar(ldb(src+p));p++;}
        uint has=p+lit<ptr+n,offset=0,match=0,tail=0,tailptr=0;
        if(lane<lit/4) hist[lane]=get(src+p+lane*4,4);
        if(has) {
            uint q=p+lit;offset=scalar(get(src+q,2));q+=2;match=(token&15)+4;if((token&15)==15) {match+=scalar(ldb(src+q));q++;}
            uint t=scalar(ldb(src+q));q++;tail=t>>4;if(tail==15) {tail+=scalar(ldb(src+q));q++;}tailptr=q;
            if(lane>=lit/4 && lane<(lit+match)/4) hist[lane]=hist[(lit-offset)/4+((lane-lit/4)%(offset/4))];
            if(lane>=(lit+match)/4) hist[lane]=get(src+tailptr+(lane-(lit+match)/4)*4,4);
        }
        uint value=hist[lane];st(output+wave*16384+step*256+lane*4,value);ptr+=n;
    }
}

#include "optimized.clh"

#include "gdeflate.clh"
