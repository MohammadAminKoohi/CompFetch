#include "persistent_lib.clh"
#define COMMAND_BYTES 128u
#define BARRIER() __asm volatile("s_waitcnt lgkmcnt(0)\n\ts_barrier":::"memory")
INLINE ulong clock_cycles(void) {ulong value;__asm volatile("s_memtime %0\n\ts_waitcnt lgkmcnt(0)":"=s"(value)::"memory");return value;}
INLINE void stamp(__global uchar *p,ulong value) {st(p,(uint)value);st(p+4,(uint)(value>>32));}
// Queue loads bypass L1 but remain coherent/cacheable in L2.
INLINE uint qload(const __global uchar *p) {uint x;__asm volatile("flat_load_dword %0, %1 glc\n\ts_waitcnt vmcnt(0)":"=v"(x):"v"(p):"memory");return x;}
INLINE void qstore(__global uchar *p,uint x) {__asm volatile("flat_store_dword %0, %1 glc\n\ts_waitcnt vmcnt(0)"::"v"(p),"v"(x):"memory");}
INLINE ulong address(uint lo,uint hi) {return (ulong)lo|((ulong)hi<<32);}
INLINE void backoff(uint n) {if(n==1)__asm volatile("s_sleep 1");else if(n==2)__asm volatile("s_sleep 2");else if(n==4)__asm volatile("s_sleep 4");else __asm volatile("s_sleep 4\n\ts_sleep 4");}
INLINE uint load_src_async(const __global uchar *p) {uint x;__asm volatile("flat_load_dword %0, %1 glc":"=v"(x):"v"(p):"memory");return x;}
INLINE uint wait4(uint a,uint *b,uint *c,uint *d) {
    a=ready(a);
    __asm volatile("":"+v"(*b),"+v"(*c),"+v"(*d):"v"(a));
    return a;
}
INLINE uint wait8(uint a,uint *b,uint *c,uint *d,uint *e,uint *f,uint *g,uint *h) {
    a=ready(a);
    __asm volatile("":"+v"(*b),"+v"(*c),"+v"(*d),"+v"(*e),"+v"(*f),"+v"(*g),"+v"(*h):"v"(a));
    return a;
}
INLINE uint crc_words(const __global uchar *src,uint lane,__local uint *table) {
    uint acc=0;
    for(uint step=0;step<64;step++) {
        acc=crc_accumulate(acc,ld(src+step*256+lane*4),table);
    }
    return crc_finish(acc,lane,table);
}
INLINE void raw_copy(const __global uchar *src,__global uchar *dst,uint lw,uint lane) {
    uint base=lw*16;
    for(uint step=base;step<base+16;step++)store_async(dst+step*256+lane*4,ready(load_src_async(src+step*256+lane*4)));
    drain();
    BARRIER();
}

INLINE void sample_from_word(uint word,__global uint *metrics,uint lane) {
    uint prev=shuffle(word,(lane-1)&63),delta=word-prev,overflow=((word^prev)&(word^delta))>>31;
    uint z=pop(ballot(lane<16&&word==0)),d=pop(ballot(lane>0&&lane<16&&!overflow&&leading(delta)>=17));
    uint e=pop(ballot(lane>0&&lane<16&&word!=0&&leading_u((word^prev)<<1)>=6));
    uint count=lane==0?z:lane==1?d:e;
    if(lane<3)store_async((__global uchar *)(metrics+lane),count);
}
INLINE uint fp_shuffle4(uint word,uint lane) {
    uint g=lane&~3u,k=(lane&3u)*8u;
    uint p0=(shuffle(word,g)>>k)&0xffu,p1=((shuffle(word,g+1u)>>k)&0xffu)<<8;
    uint p2=((shuffle(word,g+2u)>>k)&0xffu)<<16,p3=((shuffle(word,g+3u)>>k)&0xffu)<<24;
    uint r;
    __asm("v_or_b32 %0, %1, %2\n\tv_or_b32 %0, %0, %3\n\tv_or_b32 %0, %0, %4":"=&v"(r):"v"(p0),"v"(p1),"v"(p2),"v"(p3));
    return r;
}
INLINE uint zero_v2_block(uint word,__global uchar *dst,uint step,uint ptr,uint lane) {
    ulong mask=ballot(word!=0);uint idx=rank(mask),n=pop(mask);
    if(lane<2)store_async(dst+step*8+lane*4,lane==0?(uint)mask:(uint)(mask>>32));
    if(word!=0)store_async(dst+ptr+idx*4,word);
    return ptr+n*4;
}
INLINE uint zero_v2_encode(const __global uchar *src,__global uchar *dst,__global uint *metrics,uint lw,uint lane,__local uint *desc) {
    uint base=lw*16,local_sz=0;
    for(uint step=base;step<base+16;step+=4) {
        uint w0=load_src_async(src+(step+0)*256+lane*4);
        uint w1=load_src_async(src+(step+1)*256+lane*4);
        uint w2=load_src_async(src+(step+2)*256+lane*4);
        uint w3=load_src_async(src+(step+3)*256+lane*4);
        w0=wait4(w0,&w1,&w2,&w3);
        if(lw==0&&step==0)sample_from_word(w0,metrics,lane);
        local_sz+=(pop(ballot(w0!=0))+pop(ballot(w1!=0))+pop(ballot(w2!=0))+pop(ballot(w3!=0)))*4;
    }
    if(lane==0)desc[34+lw]=local_sz;
    BARRIER();
    uint total=512+scalar(desc[34])+scalar(desc[35])+scalar(desc[36])+scalar(desc[37]);
    if(total<=16384u-256u) {
        uint ptr=512+(lw>=1?scalar(desc[34]):0)+(lw>=2?scalar(desc[35]):0)+(lw>=3?scalar(desc[36]):0);
        for(uint step=base;step<base+16;step+=2) {
            uint w0=load_src_async(src+(step+0)*256+lane*4);
            uint w1=load_src_async(src+(step+1)*256+lane*4);
            w0=ready(w0);__asm volatile("":"+v"(w1):"v"(w0));
            ptr=zero_v2_block(w0,dst,step+0,ptr,lane);
            ptr=zero_v2_block(w1,dst,step+1,ptr,lane);
        }
        drain();
        BARRIER();
    }
    return total;
}
INLINE void zero_v2_decode(const __global uchar *src,__global uchar *dst,uint lw,uint lane,__local uint *desc) {
    uint m=0;
    if(lane<32)m=load_src_async(src+lw*128+lane*4);
    m=ready(m);
    uint sz=lane<32?popcount(m)*4:0;
    sz+=__builtin_amdgcn_ds_swizzle(sz,0x041f);
    if(lane&1)sz=0;
    uint sum=sz;
    for(uint stride=2;stride<32;stride<<=1) {
        uint prev=shuffle(sum,(lane-stride)&63);
        if(lane>=stride)sum+=prev;
    }
    uint blk_off=sum-sz;
    if(lane==30)desc[34+lw]=sum;
    BARRIER();
    uint base_off=512+(lw>=1?scalar(desc[34]):0)+(lw>=2?scalar(desc[35]):0)+(lw>=3?scalar(desc[36]):0);
    blk_off+=base_off;

    uint step_base=lw*16;
    for(uint b=0;b<16;b+=4) {
        ulong mask0=(ulong)scalar(shuffle(m,b*2+0))|((ulong)scalar(shuffle(m,b*2+1))<<32);
        ulong mask1=(ulong)scalar(shuffle(m,b*2+2))|((ulong)scalar(shuffle(m,b*2+3))<<32);
        ulong mask2=(ulong)scalar(shuffle(m,b*2+4))|((ulong)scalar(shuffle(m,b*2+5))<<32);
        ulong mask3=(ulong)scalar(shuffle(m,b*2+6))|((ulong)scalar(shuffle(m,b*2+7))<<32);
        uint off0=scalar(shuffle(blk_off,b*2+0)),off1=scalar(shuffle(blk_off,b*2+2));
        uint off2=scalar(shuffle(blk_off,b*2+4)),off3=scalar(shuffle(blk_off,b*2+6));
        uint w0=0,w1=0,w2=0,w3=0;
        if((mask0>>lane)&1)w0=load_src_async(src+off0+rank(mask0)*4);
        if((mask1>>lane)&1)w1=load_src_async(src+off1+rank(mask1)*4);
        if((mask2>>lane)&1)w2=load_src_async(src+off2+rank(mask2)*4);
        if((mask3>>lane)&1)w3=load_src_async(src+off3+rank(mask3)*4);
        w0=wait4(w0,&w1,&w2,&w3);
        store_async(dst+(step_base+b+0)*256+lane*4,w0);
        store_async(dst+(step_base+b+1)*256+lane*4,w1);
        store_async(dst+(step_base+b+2)*256+lane*4,w2);
        store_async(dst+(step_base+b+3)*256+lane*4,w3);
    }
    drain();
    BARRIER();
}

INLINE uint bdi_v2_size(uint word) {
    ulong nz=ballot(word!=0);
    uint base=shuffle(word,first(nz)&63);
    uint use_base=(nz==~(ulong)0);
    ulong mask=use_base?ballot(word!=base):nz;
    uint n=pop(mask);
    uint delta=word-base;
    uint active=use_base?(word!=base):(word!=0);
    uint overflow=((word^base)&(word^delta))>>31,signs=leading(delta);
    uint w1=min(pop(ballot(active&&(overflow||signs<25))),1u);
    uint w2=min(pop(ballot(active&&(overflow||signs<17))),1u);
    uint width=1u+w1+(w2<<1);
    return (n*width+3)&~3u;
}
INLINE uint bdi_v2_block(uint word,__global uchar *dst,uint step,uint ptr,uint lane) {
    ulong nz=ballot(word!=0);
    uint base=shuffle(word,first(nz)&63);
    uint use_base=(nz==~(ulong)0);
    ulong mask=use_base?ballot(word!=base):nz;
    uint n=pop(mask),idx=rank(mask),delta=word-base;
    uint active=use_base?(word!=base):(word!=0);
    uint overflow=((word^base)&(word^delta))>>31,signs=leading(delta);
    uint w1=min(pop(ballot(active&&(overflow||signs<25))),1u);
    uint w2=min(pop(ballot(active&&(overflow||signs<17))),1u);
    uint width=1u+w1+(w2<<1);
    uint address=active?idx:n+rank(~mask);
    uint dense=__builtin_amdgcn_ds_permute(address*4,delta);if(lane>=n)dense=0;
    uint header=lane==0?base:lane==1?(uint)mask:lane==2?(uint)(mask>>32):(width|(use_base<<3));
    if(lane<4)store_async(dst+step*16+lane*4,header);
    uint packed=dense;
    if(width<4){uint part=dense&(width==1?255u:65535u);packed=part|((uint)__builtin_amdgcn_ds_swizzle(part,0x041f)<<(width*8));
        if(width==1)packed|=(uint)__builtin_amdgcn_ds_swizzle(packed,0x081f)<<16;}
    uint shift=width==1?2u:(width==2?1u:0u);
    if(lane<n&&(lane&((1u<<shift)-1u))==0)store_async(dst+ptr+(lane>>shift)*4,packed);
    return ptr+((n*width+3)&~3u);
}
INLINE uint bdi_v2_encode(const __global uchar *src,__global uchar *dst,__global uint *metrics,uint lw,uint lane,uint do_shuffle,__local uint *desc) {
    uint base=lw*16,local_sz=0;
    for(uint step=base;step<base+16;step++) {
        uint w0=ready(load_src_async(src+step*256+lane*4));
        if(lw==0&&step==0)sample_from_word(w0,metrics,lane);
        if(do_shuffle)w0=fp_shuffle4(w0,lane);
        local_sz+=bdi_v2_size(w0);
    }
    if(lane==0)desc[34+lw]=local_sz;
    BARRIER();
    uint total=1024+scalar(desc[34])+scalar(desc[35])+scalar(desc[36])+scalar(desc[37]);
    if(total<=16384u-256u) {
        uint ptr=1024+(lw>=1?scalar(desc[34]):0)+(lw>=2?scalar(desc[35]):0)+(lw>=3?scalar(desc[36]):0);
        for(uint step=base;step<base+16;step++) {
            uint w0=ready(load_src_async(src+step*256+lane*4));
            if(do_shuffle)w0=fp_shuffle4(w0,lane);
            ptr=bdi_v2_block(w0,dst,step,ptr,lane);
        }
        drain();
        BARRIER();
    }
    return total;
}
INLINE uint bdi_v2_unpack(uint packed,uint idx,uint width,uint use_base,uint base,ulong mask,uint lane,uint do_shuffle) {
    uint raw=packed>>((idx*width&3u)*8u);
    int delta=(int)raw;
    if(width==1)delta=(int)(raw<<24)>>24;
    else if(width==2)delta=(int)(raw<<16)>>16;
    uint word=((mask>>lane)&1)?base+(uint)delta:(use_base?base:0u);
    return do_shuffle?fp_shuffle4(word,lane):word;
}
INLINE void bdi_v2_decode(const __global uchar *src,__global uchar *dst,uint lw,uint lane,uint do_shuffle,__local uint *desc) {
    uint h0=0,h1=0,h2=0,h3=0;
    if(lane<16) {
        h0=load_src_async(src+(lw*16+lane)*16);
        h1=load_src_async(src+(lw*16+lane)*16+4);
        h2=load_src_async(src+(lw*16+lane)*16+8);
        h3=load_src_async(src+(lw*16+lane)*16+12);
        h0=wait4(h0,&h1,&h2,&h3);
    }
    uint sz=lane<16?(((popcount(h1)+popcount(h2))*(h3&7u)+3u)&~3u):0;
    uint sum=sz;
    for(uint stride=1;stride<16;stride<<=1) {
        uint prev=shuffle(sum,(lane-stride)&63);
        if(lane>=stride)sum+=prev;
    }
    uint blk_off=sum-sz;
    if(lane==15)desc[34+lw]=sum;
    BARRIER();
    uint base_off=1024+(lw>=1?scalar(desc[34]):0)+(lw>=2?scalar(desc[35]):0)+(lw>=3?scalar(desc[36]):0);
    blk_off+=base_off;

    uint step_base=lw*16;
    for(uint b=0;b<16;b++) {
        uint base0=scalar(shuffle(h0,b)),rw0=scalar(shuffle(h3,b)),off0=scalar(shuffle(blk_off,b));
        ulong mask0=(ulong)scalar(shuffle(h1,b))|((ulong)scalar(shuffle(h2,b))<<32);
        uint w0=rw0&7u,ub0=rw0>>3u,idx0=rank(mask0),p0=0;
        if((mask0>>lane)&1)p0=ready(load_src_async(src+off0+(idx0*w0&~3u)));
        store_async(dst+(step_base+b)*256+lane*4,bdi_v2_unpack(p0,idx0,w0,ub0,base0,mask0,lane,do_shuffle));
    }
    drain();
    BARRIER();
}

INLINE uint wave_min_u32(uint v,uint lane) {
    v=min(v,shuffle(v,lane^32u));
    v=min(v,shuffle(v,lane^16u));
    v=min(v,shuffle(v,lane^8u));
    v=min(v,shuffle(v,lane^4u));
    v=min(v,shuffle(v,lane^2u));
    v=min(v,shuffle(v,lane^1u));
    return scalar(v);
}
INLINE uint wave_max_u32(uint v,uint lane) {
    v=max(v,shuffle(v,lane^32u));
    v=max(v,shuffle(v,lane^16u));
    v=max(v,shuffle(v,lane^8u));
    v=max(v,shuffle(v,lane^4u));
    v=max(v,shuffle(v,lane^2u));
    v=max(v,shuffle(v,lane^1u));
    return scalar(v);
}
INLINE uint exp_bits_for_range(uint range) {
    if(range==0u)return 0u;
    if(range<=1u)return 1u;
    if(range<=3u)return 2u;
    if(range<=7u)return 3u;
    if(range<=15u)return 4u;
    return 8u;
}
INLINE uint fp_plane_header(uint word,uint lane) {
    if(ballot(word!=0u)==0ul)return 0u;
    uint b0_e=(word>>7)&0xffu,b1_e=(word>>23)&0xffu;
    uint b_min=wave_min_u32(min(b0_e,b1_e),lane);
    uint b_max=wave_max_u32(max(b0_e,b1_e),lane);
    uint b_eb=exp_bits_for_range(b_max-b_min);
    if(b_eb<=4u)return 1u|(b_eb<<8)|(b_min<<16);
    uint f_min=wave_min_u32(b1_e,lane),f_max=wave_max_u32(b1_e,lane);
    uint f_eb=exp_bits_for_range(f_max-f_min);
    if(f_eb<=4u)return 3u|(f_eb<<8)|(f_min<<16);
    return 2u;
}
INLINE uint fp_plane_block_size(uint hdr) {
    uint m=hdr&0xffu,eb=(hdr>>8)&0xffu;
    uint mode;__asm("v_mov_b32 %0, %1":"=v"(mode):"v"(m));
    uint sz=256u;
    if(mode==0u)sz=0u;
    else if(mode==1u)sz=(8u+eb)<<4;
    else if(mode==3u)sz=(24u+eb)<<3;
    return sz;
}
INLINE void store_ballot1(ulong m0,__global uchar *dst,uint ptr,uint lane) {
    if(lane<2u)store_async(dst+ptr+lane*4u,lane==0u?(uint)m0:(uint)(m0>>32));
}
INLINE void store_ballot2(ulong m0,ulong m1,__global uchar *dst,uint ptr,uint lane) {
    uint v=(lane==0u)?(uint)m0:((lane==1u)?(uint)(m0>>32):((lane==2u)?(uint)m1:(uint)(m1>>32)));
    if(lane<4u)store_async(dst+ptr+lane*4u,v);
}
INLINE uint plane_bit(uint pvec,uint pair_idx,uint lane) {
    uint dw=(lane>=32u)?(pair_idx*2u+1u):(pair_idx*2u);
    uint m=shuffle(pvec,dw);
    return (m>>(lane&31u))&1u;
}
// 0-LDS BF16/FP32 Sign+Exponent-Plane codec (id=6).
// Header-first split layout: 64 x 4 B = 256 B headers at offset 0, followed by
// packed bit-plane payload (1 coalesced store/load per 256 B step on gfx803).
INLINE uint fp_plane_encode(const __global uchar *src,__global uchar *dst,__global uint *metrics,uint lw,uint lane,__local uint *desc,__local uint *lhdr) {
    uint base=lw*16u,local_sz=0u;
    for(uint step=base;step<base+16u;step++) {
        uint w0=ready(load_src_async(src+step*256u+lane*4u));
        if(lw==0u&&step==0u)sample_from_word(w0,metrics,lane);
        uint h=scalar(fp_plane_header(w0,lane));
        if(lane==0u)lhdr[step]=h;
        local_sz+=fp_plane_block_size(h);
    }
    if(lane==0u)desc[34u+lw]=local_sz;
    BARRIER();
    uint total=256u+scalar(desc[34u])+scalar(desc[35u])+scalar(desc[36u])+scalar(desc[37u]);
    if(total<=16384u-256u) {
        uint ptr=256u+(lw>=1u?scalar(desc[34u]):0u)+(lw>=2u?scalar(desc[35u]):0u)+(lw>=3u?scalar(desc[36u]):0u);
        for(uint step=base;step<base+16u;step++) {
            uint word=ready(load_src_async(src+step*256u+lane*4u));
            uint hdr=scalar(lhdr[step]);
            if(lane==0u)store_async(dst+step*4u,hdr);
            uint mode=scalar(hdr&0xffu),eb=scalar((hdr>>8)&0xffu),min_e=scalar((hdr>>16)&0xffu);
            if(mode==1u) {
                uint b0=word&0xffffu,b1=word>>16;
                uint de0=((b0>>7)&0xffu)-min_e,de1=((b1>>7)&0xffu)-min_e;
                uint m0=b0&0x7fu,m1=b1&0x7fu;
                uint out_dw=0u,oi=0u;
                ulong s0=ballot(b0>>15),s1=ballot(b1>>15);
                if(lane==0u)out_dw=(uint)s0;
                else if(lane==1u)out_dw=(uint)(s0>>32);
                else if(lane==2u)out_dw=(uint)s1;
                else if(lane==3u)out_dw=(uint)(s1>>32);
                oi=4u;
                for(uint k=0u;k<eb;k++) {
                    ulong a0=ballot((de0>>k)&1u),a1=ballot((de1>>k)&1u);
                    if(lane==oi)out_dw=(uint)a0;
                    else if(lane==oi+1u)out_dw=(uint)(a0>>32);
                    else if(lane==oi+2u)out_dw=(uint)a1;
                    else if(lane==oi+3u)out_dw=(uint)(a1>>32);
                    oi+=4u;
                }
                for(uint k=0u;k<7u;k++) {
                    ulong a0=ballot((m0>>k)&1u),a1=ballot((m1>>k)&1u);
                    if(lane==oi)out_dw=(uint)a0;
                    else if(lane==oi+1u)out_dw=(uint)(a0>>32);
                    else if(lane==oi+2u)out_dw=(uint)a1;
                    else if(lane==oi+3u)out_dw=(uint)(a1>>32);
                    oi+=4u;
                }
                if(lane<oi)store_async(dst+ptr+lane*4u,out_dw);
                ptr+=oi<<2;
            } else if(mode==3u) {
                uint de=((word>>23)&0xffu)-min_e;
                uint m=word&0x7fffffu;
                uint out_dw=0u,oi=0u;
                ulong s=ballot(word>>31);
                if(lane==0u)out_dw=(uint)s;
                else if(lane==1u)out_dw=(uint)(s>>32);
                oi=2u;
                for(uint k=0u;k<eb;k++) {
                    ulong a=ballot((de>>k)&1u);
                    if(lane==oi)out_dw=(uint)a;
                    else if(lane==oi+1u)out_dw=(uint)(a>>32);
                    oi+=2u;
                }
                for(uint k=0u;k<23u;k++) {
                    ulong a=ballot((m>>k)&1u);
                    if(lane==oi)out_dw=(uint)a;
                    else if(lane==oi+1u)out_dw=(uint)(a>>32);
                    oi+=2u;
                }
                if(lane<oi)store_async(dst+ptr+lane*4u,out_dw);
                ptr+=oi<<2;
            } else if(mode==2u) {
                store_async(dst+ptr+lane*4u,word);
                ptr+=256u;
            }
        }
        drain();
        BARRIER();
    }
    return total;
}
INLINE void fp_plane_decode(const __global uchar *src,__global uchar *dst,uint lw,uint lane,__local uint *desc) {
    uint hdr=0u;
    if(lane<16u)hdr=load_src_async(src+(lw*16u+lane)*4u);
    hdr=ready(hdr);
    uint sz=lane<16u?fp_plane_block_size(hdr):0u;
    uint sum=sz;
    for(uint stride=1u;stride<16u;stride<<=1u) {
        uint prev=shuffle(sum,(lane-stride)&63u);
        if(lane>=stride)sum+=prev;
    }
    uint blk_off=sum-sz;
    if(lane==15u)desc[34u+lw]=sum;
    BARRIER();
    uint base_off=256u+(lw>=1u?scalar(desc[34u]):0u)+(lw>=2u?scalar(desc[35u]):0u)+(lw>=3u?scalar(desc[36u]):0u);
    blk_off+=base_off;

    uint step_base=lw*16u;
    for(uint b=0u;b<16u;b++) {
        uint h=scalar(shuffle(hdr,b));
        uint off=scalar(shuffle(blk_off,b));
        uint mode=scalar(h&0xffu),eb=scalar((h>>8)&0xffu),min_e=scalar((h>>16)&0xffu);
        uint word=0u;
        if(mode==0u) {
            word=0u;
        } else if(mode==1u) {
            uint dw_count=(8u+eb)<<2;
            uint pvec=0u;
            if(lane<dw_count)pvec=ready(load_src_async(src+off+lane*4u));
            uint s0=plane_bit(pvec,0u,lane),s1=plane_bit(pvec,1u,lane);
            uint de0=0u,de1=0u,pidx=2u;
            for(uint k=0u;k<eb;k++) {
                de0|=plane_bit(pvec,pidx,lane)<<k;
                de1|=plane_bit(pvec,pidx+1u,lane)<<k;
                pidx+=2u;
            }
            uint m0=0u,m1=0u;
            for(uint k=0u;k<7u;k++) {
                m0|=plane_bit(pvec,pidx,lane)<<k;
                m1|=plane_bit(pvec,pidx+1u,lane)<<k;
                pidx+=2u;
            }
            uint b0=(s0<<15)|((min_e+de0)<<7)|m0;
            uint b1=(s1<<15)|((min_e+de1)<<7)|m1;
            word=b0|(b1<<16);
        } else if(mode==3u) {
            uint dw_count=(24u+eb)<<1;
            uint pvec=0u;
            if(lane<dw_count)pvec=ready(load_src_async(src+off+lane*4u));
            uint s=plane_bit(pvec,0u,lane);
            uint de=0u,pidx=1u;
            for(uint k=0u;k<eb;k++) {
                de|=plane_bit(pvec,pidx,lane)<<k;
                pidx+=1u;
            }
            uint m=0u;
            for(uint k=0u;k<23u;k++) {
                m|=plane_bit(pvec,pidx,lane)<<k;
                pidx+=1u;
            }
            word=(s<<31)|((min_e+de)<<23)|m;
        } else {
            word=ready(load_src_async(src+off+lane*4u));
        }
        store_async(dst+(step_base+b)*256u+lane*4u,word);
    }
    drain();
    BARRIER();
}

// 4-SIMD workgroups (256 work-items = 4 wave64s) occupy actual CU registers and LDS.
// Commands and head/tail counters are in allocated global memory. Each ring is
// SPSC: one DMA queue producer and one owning workgroup (wave 0 polls/completes).
__kernel __attribute__((reqd_work_group_size(256, 1, 1)))
void persistent_codec(__global uchar *ocq,__global uchar *idq,
                      const __global uint *crc_table,uint depth) {
    __local uint tables[1152];__local uchar workspace[6144];__local uint desc[40];__local uint lhdr[64];
    uint lid=(uint)get_local_id(0),lane=lid&63u,lw=scalar(lid>>6),worker=scalar((uint)get_group_id(0));
    for(uint i=lid;i<1152;i+=256)tables[i]=crc_table[i];
    drain();
    BARRIER();
    uint stride=64+depth*COMMAND_BYTES,oh=0,ih=0,idle=1;
    __global uchar *oq=ocq+worker*stride,*iq=idq+worker*stride;
    if(lid==0)qstore(oq+12,1);
    for(;;) {
        uint inbound=0,head=0;
        __global uchar *q=0,*d=0;
        if(lw==0) {
            for(;;) {
                uint it=scalar(qload(iq+4)),ot=scalar(qload(oq+4));
                inbound=ih!=it;head=inbound?ih:oh;
                if(!inbound&&oh==ot) {
                    if(scalar(qload(oq+8))){if(lane==0)desc[32]=1;break;}
                    backoff(idle);idle=min(idle*2,8u);continue;
                }
                idle=1;q=inbound?iq:oq;d=q+64+(head&(depth-1))*COMMAND_BYTES;
                if(lane<32)desc[lane]=qload(d+lane*4);
                if(lane==0){desc[32]=0;desc[33]=inbound;}
                break;
            }
        }
        BARRIER();
        if(scalar(desc[32]))return;
        uint serial=scalar(desc[0]),op=scalar(desc[1]);
        __global uchar *src=(__global uchar *)address(scalar(desc[2]),scalar(desc[3]));
        __global uchar *dst=(__global uchar *)address(scalar(desc[4]),scalar(desc[5]));
        __global uchar *scratch=(__global uchar *)address(scalar(desc[6]),scalar(desc[7]));
        uint id=scalar(desc[8]),n=scalar(desc[9]),expected=scalar(desc[10]),flags=scalar(desc[11]);
        __global uchar *record=ocq+0xf000+(serial&63)*64;
        if(lid==0&&(flags&4)){stamp(record,clock_cycles());st(record+32,op);st(record+36,serial);}
        uint error=(id>6||op<1||op>2),size=16384,crc=0,skip_crc=(flags&8)!=0;
        if(flags&2)__asm volatile("s_setprio 3");else __asm volatile("s_setprio 0");
        // Device bodies use global wave IDs; rebasing retains their exact
        // 16-KiB/32-KiB indexing without copying into host-side buffers.
        const __global uchar *in=(const __global uchar *)((ulong)src-worker*(op==1?16384:32768));
        __global uchar *out=(__global uchar *)((ulong)dst-worker*(op==1?32768:16384));
        __global uint *sizes=(__global uint *)((ulong)d+(op==1?48:36)-worker*4);
        __global uint *metrics=(__global uint *)((ulong)scratch-worker*12);
        if(!error&&op==1) {
            if(id==0)size=16385;
            else if(id==1)size=zero_v2_encode(src,dst,metrics+worker*3,lw,lane,desc);
            else if(id==2)size=bdi_v2_encode(src,dst,metrics+worker*3,lw,lane,0,desc);
            else if(id==6)size=fp_plane_encode(src,dst,metrics+worker*3,lw,lane,desc,lhdr);
            else {
                if(lw==0) {
                    if(id==3) {
                        uint word=sample_fast(src,metrics+worker*3,lane),ptr=0;
                        if(lane>=16)word=load_async(src+lane*4);word=ready(word);
                        for(uint step=0;step<64;step++) {
                            uint next=0;if(step<63)next=load_async(src+(step+1)*256+lane*4);
                            ptr=bpc_fast_block(word,dst,ptr,lane);
                            if(!skip_crc)crc=crc_accumulate(crc,word,tables);
                            if(step<63)word=ready(next);
                        }
                        if(!skip_crc)crc=crc_finish(crc,lane,tables);
                        drain();if(lane==0)qstore(d+48,ptr);
                        size=scalar(qload(d+48));
                    } else if(id==4){device_lz4_fast_compress(in,out,sizes,metrics,workspace);drain();size=scalar(qload(d+48));}
                    else {gf_compress_body(in,out,sizes,metrics,(__local ushort *)workspace,(__local uint *)(workspace+2048),1);drain();size=scalar(qload(d+48));}
                    if(lane==0)desc[38]=size;
                }
                BARRIER();
                size=scalar(desc[38]);
            }
            if(size>16384-256){raw_copy(src,dst,lw,lane);size=16384;flags&=~1u;}else flags|=1;
            if(lid==0&&(flags&4))stamp(record+8,clock_cycles());
            if(!skip_crc&&id!=3&&lw==0)crc=crc_words(src,lane,tables);
        } else if(!error) {
            if(n==0||n>16384)error=1;
            else if(!(flags&1))raw_copy(src,dst,lw,lane);
            else if(id==1)zero_v2_decode(src,dst,lw,lane,desc);
            else if(id==2)bdi_v2_decode(src,dst,lw,lane,0,desc);
            else if(id==6)fp_plane_decode(src,dst,lw,lane,desc);
            else {
                if(lw==0) {
                    if(id==3)crc=device_bpc_fast_decompress(in,out,sizes,workspace,tables);
                    else if(id==4)device_lz4_fast_decompress(in,out,sizes,workspace);
                    else if(id==5){if(lane==0)st(scratch+16384,~0u);gf_decompress_body(in,out,sizes,(__global uchar *)((ulong)scratch-worker*GF_SCRATCH_STRIDE),(__local uint *)workspace);if(scalar(ld(scratch+16384))!=0)error=1;}
                    else error=1;
                }
                BARRIER();
            }
            if(lid==0&&(flags&4))stamp(record+8,clock_cycles());
            if(!error&&!skip_crc&&lw==0){if(!(flags&1)||id!=3)crc=crc_words(dst,lane,tables);if(crc!=expected)error=2;}
        }
        if(lw==0) {
            if(lane==0&&(flags&4)){stamp(record+16,clock_cycles());st(record+40,size);}
            drain();if(lane==0){qstore(d+48,size);qstore(d+52,crc);qstore(d+44,flags);qstore(d+60,error);qstore(d+56,3);}
            if(!(flags&16u))while(scalar(qload(d+56))!=0)backoff(1);
            if(inbound)ih++;else oh++;
            if(lane==0)qstore(q,inbound?ih:oh);
        }
    }
}
