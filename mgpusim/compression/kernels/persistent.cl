#include "persistent_lib.clh"
#define COMMAND_BYTES 128u
INLINE ulong clock_cycles(void) {ulong value;__asm volatile("s_memtime %0\n\ts_waitcnt lgkmcnt(0)":"=s"(value)::"memory");return value;}
INLINE void stamp(__global uchar *p,ulong value) {st(p,(uint)value);st(p+4,(uint)(value>>32));}
// Queue loads bypass L1 but remain coherent/cacheable in L2.
INLINE uint qload(const __global uchar *p) {uint x;__asm volatile("flat_load_dword %0, %1 glc\n\ts_waitcnt vmcnt(0)":"=v"(x):"v"(p):"memory");return x;}
INLINE void qstore(__global uchar *p,uint x) {__asm volatile("flat_store_dword %0, %1 glc\n\ts_waitcnt vmcnt(0)"::"v"(p),"v"(x):"memory");}
INLINE ulong address(uint lo,uint hi) {return (ulong)lo|((ulong)hi<<32);}
INLINE void backoff(uint n) {if(n==1)__asm volatile("s_sleep 1");else if(n==2)__asm volatile("s_sleep 2");else if(n==4)__asm volatile("s_sleep 4");else __asm volatile("s_sleep 4\n\ts_sleep 4");}
INLINE uint crc_words(const __global uchar *src,uint lane,__local uint *table) {
    uint acc=0;
    for(uint step=0;step<64;step++) {
        acc=crc_accumulate(acc,ld(src+step*256+lane*4),table);
    }
    return crc_finish(acc,lane,table);
}
INLINE void raw_copy(const __global uchar *src,__global uchar *dst,uint lane) {for(uint s=0;s<64;s++)store_async(dst+s*256+lane*4,ready(load_async(src+s*256+lane*4)));drain();}

// Four/eight independent wave64 workgroups occupy actual CU registers and LDS.
// Commands and head/tail counters are in allocated global memory. Each ring is
// SPSC: one DMA queue producer and one owning wavefront; no hidden host CAS.
__kernel void persistent_codec(__global uchar *ocq,__global uchar *idq,
                                const __global uint *crc_table,uint depth) {
    __local uint tables[1152];__local uchar workspace[6144];
    uint lane=get_local_id(0)&63,worker=scalar((uint)(get_global_id(0)>>6));
    for(uint i=lane;i<1152;i+=64)tables[i]=crc_table[i];
    __asm volatile("s_waitcnt vmcnt(0) lgkmcnt(0)":::"memory");
    uint stride=64+depth*COMMAND_BYTES,oh=0,ih=0,idle=1;
    __global uchar *oq=ocq+worker*stride,*iq=idq+worker*stride;
    if(lane==0)qstore(oq+12,1);
    for(;;) {
        uint it=scalar(qload(iq+4)),ot=scalar(qload(oq+4));
        uint inbound=ih!=it,head=inbound?ih:oh;
        if(!inbound&&oh==ot) {if(scalar(qload(oq+8)))return;backoff(idle);idle=min(idle*2,8u);continue;}
        idle=1;__global uchar *q=inbound?iq:oq,*d=q+64+(head&(depth-1))*COMMAND_BYTES;
        uint f=lane<32?qload(d+lane*4):0;
        uint op=scalar(shuffle(f,1)),id=scalar(shuffle(f,8)),n=scalar(shuffle(f,9));
        uint expected=scalar(shuffle(f,10)),flags=scalar(shuffle(f,11));
        __global uchar *src=(__global uchar *)address(shuffle(f,2),shuffle(f,3));
        __global uchar *dst=(__global uchar *)address(shuffle(f,4),shuffle(f,5));
        __global uchar *scratch=(__global uchar *)address(shuffle(f,6),shuffle(f,7));
        uint serial=scalar(shuffle(f,0));
        __global uchar *record=ocq+0xf000+(serial&63)*64;
        if(lane==0&&(flags&4)){stamp(record,clock_cycles());st(record+32,op);st(record+36,serial);}
        uint error=(id>5||op<1||op>2),size=16384,crc=0;
        if(flags&2)__asm volatile("s_setprio 3");else __asm volatile("s_setprio 0");
        // Device bodies use global wave IDs; rebasing retains their exact
        // 16-KiB/32-KiB indexing without copying into host-side buffers.
        const __global uchar *in=(const __global uchar *)((ulong)src-worker*(op==1?16384:32768));
        __global uchar *out=(__global uchar *)((ulong)dst-worker*(op==1?32768:16384));
        __global uint *sizes=(__global uint *)((ulong)d+(op==1?48:36)-worker*4);
        __global uint *metrics=(__global uint *)((ulong)scratch-worker*12);
        if(!error&&op==1) {
            if(id==0)raw_copy(src,dst,lane);
            else if(id<=3) {
                uint word=sample_fast(src,metrics+worker*3,lane),ptr=0;
                if(lane>=16)word=load_async(src+lane*4);word=ready(word);
                for(uint step=0;step<64;step++) {
                    uint next=0;if(step<63)next=load_async(src+(step+1)*256+lane*4);
                    if(id==1)ptr=zero_fast_block(word,dst,ptr,lane);
                    else if(id==2)ptr=bdi_aligned_block(word,dst,ptr,lane);
                    else ptr=bpc_fast_block(word,dst,ptr,lane);
                    crc=crc_accumulate(crc,word,tables);
                    if(step<63)word=ready(next);
                }
                crc=crc_finish(crc,lane,tables);
                drain();if(lane==0)qstore(d+48,ptr);
            } else if(id==4)device_lz4_fast_compress(in,out,sizes,metrics,workspace);
            else gf_compress_body(in,out,sizes,metrics,(__local ushort *)workspace,(__local uint *)(workspace+2048),1);
            drain();size=id==0?16384:scalar(qload(d+48));
            if(size>=16384){raw_copy(src,dst,lane);size=16384;flags&=~1u;}else flags|=1;
            if(lane==0&&(flags&4))stamp(record+8,clock_cycles());
            if(id==0||id>=4)crc=crc_words(src,lane,tables);
        } else if(!error) {
            if(n==0||n>16384)error=1;
            else if(!(flags&1))raw_copy(src,dst,lane);
            else if(id==1)crc=device_zero_fast_decompress(in,out,sizes,workspace,tables);
            else if(id==2)crc=device_bdi_aligned_decompress(in,out,sizes,workspace,tables);
            else if(id==3)crc=device_bpc_fast_decompress(in,out,sizes,workspace,tables);
            else if(id==4)device_lz4_fast_decompress(in,out,sizes,workspace);
            else if(id==5){if(lane==0)st(scratch+16384,~0u);gf_decompress_body(in,out,sizes,(__global uchar *)((ulong)scratch-worker*GF_SCRATCH_STRIDE),(__local uint *)workspace);if(scalar(ld(scratch+16384))!=0)error=1;}
            else error=1;
            if(lane==0&&(flags&4))stamp(record+8,clock_cycles());
            if(!error){if(!(flags&1)||id==0||id>=4)crc=crc_words(dst,lane,tables);if(crc!=expected)error=2;}
        }
        if(lane==0&&(flags&4)){stamp(record+16,clock_cycles());st(record+40,size);}
        drain();if(lane==0){qstore(d+48,size);qstore(d+52,crc);qstore(d+44,flags);qstore(d+60,error);qstore(d+56,3);}
        while(scalar(qload(d+56))!=0)backoff(1);
        if(inbound)ih++;else oh++;
        if(lane==0)qstore(q,inbound?ih:oh);
    }
}
