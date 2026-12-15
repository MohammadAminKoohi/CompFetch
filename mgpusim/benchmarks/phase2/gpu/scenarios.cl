#define INLINE static inline __attribute__((always_inline))
INLINE uint ld(const __global uchar *p) {uint x;__asm volatile("flat_load_dword %0, %1 glc\n\ts_waitcnt vmcnt(0)":"=v"(x):"v"(p):"memory");return x;}
INLINE void st(__global uchar *p,uint x) {__asm volatile("flat_store_dword %0, %1 glc\n\ts_waitcnt vmcnt(0)"::"v"(p),"v"(x):"memory");}
INLINE uint load_async(const __global uchar *p) {uint x;__asm volatile("flat_load_dword %0, %1 glc":"=v"(x):"v"(p):"memory");return x;}
INLINE uint ready(uint x) {uint y;__asm volatile("s_waitcnt vmcnt(0)\n\tv_mov_b32 %0, %1":"=v"(y):"v"(x));return y;}
INLINE void store_async(__global uchar *p,uint x) {__asm volatile("flat_store_dword %0, %1 glc"::"v"(p),"v"(x):"memory");}
INLINE void drain(void) {__asm volatile("s_waitcnt vmcnt(0) lgkmcnt(0)");}
INLINE ulong ballot(uint pred) {ulong mask;__asm("v_cmp_ne_u32_e64 %0, 0, %1":"=s"(mask):"v"(pred));return mask;}
INLINE uint first(ulong mask) {uint n;__asm("s_ff1_i32_b64 %0, %1":"=s"(n):"s"(mask):"scc");return n;}
INLINE uint shuffle(uint v,uint lane) {return __builtin_amdgcn_ds_bpermute(lane*4,v);}
INLINE uint mul24_u32(uint x) {uint b,r;__asm("v_lshlrev_b32 %0, 4, %2\n\tv_lshlrev_b32 %1, 3, %2\n\tv_add_u32 %0, vcc, %0, %1":"=&v"(r),"=&v"(b):"v"(x):"vcc");return r;}
INLINE uint mul_stride(uint x) {uint b,r;__asm("v_lshlrev_b32 %0, 11, %2\n\tv_lshlrev_b32 %1, 6, %2\n\tv_add_u32 %0, vcc, %0, %1":"=&v"(r),"=&v"(b):"v"(x):"vcc");return r;}
INLINE uint scalar(uint x) {return __builtin_amdgcn_readfirstlane(x);}
INLINE ulong ld64(const __global uchar *p) {return (ulong)ld(p)|((ulong)ld(p+4)<<32);}
INLINE void pause(void) {__builtin_amdgcn_s_sleep(1);}
INLINE ulong clock_cycles(void) {ulong value;__asm volatile("s_memtime %0\n\ts_waitcnt lgkmcnt(0)":"=s"(value)::"memory");return value;}
INLINE void stamp(__global uchar *p,ulong value) {st(p,(uint)value);st(p+4,(uint)(value>>32));}

#define STRIDE 2112u
#define DEMAND 0xe000u
#define READY 0xe004u
#define CONGESTION 0xe008u
#define SLOT_READY 0xe010u
#define TAGS 0xe100u
#define TRACE 0xd000u
#define PHYSICAL_PAGES 0xc000u
#define TEMPLATES 0x9000u
#define HEADERS 0x4200u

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
#define POOL_HITS 36u
#define PREVIOUS 40u
#define DELTA 44u
#define CONFIDENCE 48u
#define VICTIM 52u
#define POOL_MISSES 56u
#define POOL_EVICTIONS 60u
#define LOCAL_DECODES 64u
#define POOL_CLOCK 68u
#define OCQ_SEQ 72u
#define PF_DEGREE 76u
#define PF_LAST_USEFUL 80u
#define PF_LAST_UNUSED 84u
#define PF_LAST_LATE 88u
#define PF_LAST_ISSUED 92u
#define ACTIVE_CODEC 96u
#define ADAPT_STAGE 100u
#define ADAPT_NEXT_PROBE 104u
#define PREVIOUS2 108u
#define DELTA2 112u
#define CONFIDENCE2 116u
#define INFLIGHT_PAGE 128u
#define INFLIGHT_SLOT 144u
#define INFLIGHT_SEQ 160u
#define INFLIGHT_PF 176u
#define OCQ_INFLIGHT_PAGE 192u
#define OCQ_INFLIGHT_SLOT 208u
#define OCQ_INFLIGHT_SEQ 224u

#define POOL_META 0xe400u
#define POOL_MAX_ENTRIES 64u
#define POOL_ENTRY_BYTES 24u
#define POOL_BITMAP 0xea00u
#define POOL_BITMAP_WORDS 128u

#define FLAG_HIGH_PRIO 2u
#define FLAG_PROFILE 4u
#define FLAG_SKIP_CRC 8u
#define FLAG_LOCAL_DECODE 16u

INLINE uint state(const __global uchar *root,uint field) {return ld(root+STATE+field);}
INLINE void set_state(__global uchar *root,uint field,uint value) {st(root+STATE+field,value);}
INLINE void increment(__global uchar *root,uint field) {set_state(root,field,state(root,field)+1);}
INLINE uint mod_win(uint x,uint w) {
    if(w==1u)return 0u;
    if(w==2u)return x&1u;
    if(w==4u)return x&3u;
    return x%3u;
}
INLINE void wait_slot(const __global uchar *root,uint win_slot,uint sequence) {
    while(ld(root+SLOT_READY+win_slot*4)<sequence)pause();
}
INLINE void wait_page(const __global uchar *root,uint sequence) {while(ld(root+READY)<sequence)pause();}
INLINE uint lookup(const __global uchar *root,uint slots,uint page,uint lane) {
    uint tag=~0u;
    if(lane<slots)tag=load_async(root+TAGS+lane*4);
    tag=ready(tag);
    ulong m=ballot(lane<slots&&tag==page);
    return m?first(m):~0u;
}
INLINE uint victim(__global uchar *root,uint slots,uint protect,uint stream_window) {
    uint slot=state(root,VICTIM);
    for(uint k=0;k<slots;k++){
        uint busy=(slot==protect);
        for(uint w=0;w<stream_window;w++){
            if(ld(root+STATE+INFLIGHT_PAGE+w*4)!=~0u&&ld(root+STATE+INFLIGHT_SLOT+w*4)==slot)busy=1;
        }
        for(uint c=0;c<4u;c++){
            if(ld(root+STATE+OCQ_INFLIGHT_PAGE+c*4)!=~0u&&ld(root+STATE+OCQ_INFLIGHT_SLOT+c*4)==slot)busy=1;
        }
        if(!busy)break;
        slot++;if(slot==slots)slot=0;
    }
    if(slot==protect){slot++;if(slot==slots)slot=0;}
    uint next=slot+1;if(next==slots)next=0;
    set_state(root,VICTIM,next);return slot;
}
INLINE void assign_frame(__global uchar *root,uint slot,uint page,uint speculative) {
    if(ld(root+TAGS+slot*4)!=~0u)increment(root,EVICTIONS);
    if(ld(root+PREFETCH_FLAGS+slot*4))increment(root,UNUSED);
    st(root+TAGS+slot*4,page);st(root+PREFETCH_FLAGS+slot*4,speculative);
}

// 2-way stride predictor; returns stride delta if active_conf == 2, else 0.
INLINE int stride_update(__global uchar *root,uint page) {
    uint prev0=state(root,PREVIOUS),conf0=state(root,CONFIDENCE);
    int delta0=(int)state(root,DELTA);
    if(prev0==~0u){
        set_state(root,PREVIOUS,page);set_state(root,DELTA,0);set_state(root,CONFIDENCE,0);
        return 0;
    }
    int d0=(int)page-(int)prev0;
    if(d0!=0&&d0==delta0){
        conf0=min(conf0+1,2u);
        set_state(root,PREVIOUS,page);set_state(root,CONFIDENCE,conf0);
        return conf0==2?d0:0;
    }
    uint prev1=state(root,PREVIOUS2),conf1=state(root,CONFIDENCE2);
    int delta1=(int)state(root,DELTA2);
    int d1=prev1!=~0u?(int)page-(int)prev1:0;
    if(prev1!=~0u&&d1!=0&&d1==delta1){
        conf1=min(conf1+1,2u);
        set_state(root,PREVIOUS2,page);set_state(root,CONFIDENCE2,conf1);
        return conf1==2?d1:0;
    }
    if(conf0==2){
        set_state(root,PREVIOUS2,page);set_state(root,DELTA2,(uint)d1);
        set_state(root,CONFIDENCE2,d1!=0?1u:0u);
    }else{
        set_state(root,PREVIOUS,page);set_state(root,DELTA,(uint)d0);
        set_state(root,CONFIDENCE,d0!=0?1u:0u);
    }
    return 0;
}

INLINE uint pool_lookup(const __global uchar *root,uint page,uint lane) {
    uint pg=load_async(root+POOL_META+mul24_u32(lane));
    pg=ready(pg);
    ulong m=ballot(pg==page);
    return m?first(m):~0u;
}
INLINE void pool_update_extents(__global uchar *root,uint start,uint count,uint set_bits) {
    if(count==0u)return;
    uint end=start+count;
    uint first_w=start>>5u,last_w=(end-1u)>>5u;
    for(uint wi=first_w;wi<=last_w;wi++){
        uint lo=(wi==first_w)?(start&31u):0u;
        uint hi=(wi==last_w)?((end-1u)&31u):31u;
        uint nbits=hi-lo+1u;
        uint mask=(nbits==32u)?~0u:(((1u<<nbits)-1u)<<lo);
        uint w=scalar(ld(root+POOL_BITMAP+wi*4u));
        uint nw=set_bits?(w|mask):(w&~mask);
        if(nw!=w)st(root+POOL_BITMAP+wi*4u,nw);
    }
}
INLINE void pool_free_extents(__global uchar *root,uint start,uint count) {
    pool_update_extents(root,start,count,0u);
}
INLINE uint pool_find_extents(__global uchar *root,uint pool_extents,uint count) {
    uint run=0u,start=0u;
    uint words=(pool_extents+31u)>>5u;
    for(uint wi=0u;wi<words;wi++){
        uint w=scalar(ld(root+POOL_BITMAP+wi*4u));
        if(w==~0u){run=0u;continue;}
        uint base=wi<<5u;
        uint lim=min(32u,pool_extents-base);
        for(uint bi=0u;bi<lim;bi++){
            if(((w>>bi)&1u)==0u){
                if(run==0u)start=base+bi;
                run++;
                if(run==count)return start;
            }else{
                run=0u;
            }
        }
    }
    return ~0u;
}
INLINE void pool_alloc_extents(__global uchar *root,uint start,uint count) {
    pool_update_extents(root,start,count,1u);
}
INLINE uint pool_evict_one(__global uchar *root) {
    uint hand=state(root,POOL_CLOCK);
    for(uint k=0;k<POOL_MAX_ENTRIES*2;k++){
        __global uchar *ent=root+POOL_META+hand*POOL_ENTRY_BYTES;
        uint pg=scalar(ld(ent));
        if(pg!=~0u){
            uint meta=scalar(ld(ent+12));
            if(meta>=0x10000u){
                st(ent+12,meta-0x10000u);
            }else{
                uint st_ext=ld(ent+4),cnt=ld(ent+8);
                pool_free_extents(root,st_ext,cnt);
                st(ent,~0u);
                increment(root,POOL_EVICTIONS);
                uint next=hand+1;if(next==POOL_MAX_ENTRIES)next=0;
                set_state(root,POOL_CLOCK,next);
                return hand;
            }
        }
        hand++;if(hand==POOL_MAX_ENTRIES)hand=0;
    }
    return ~0u;
}

INLINE void pool_try_insert(__global uchar *dest_root,__global uchar *dest_encoded,__global uchar *pool_base,
    uint win_slot,uint pool_extents,uint page,uint lane) {
    win_slot=scalar(win_slot);
    uint hdr_off=HEADERS+win_slot*64u;
    uint codec_id=0,sub_mask=0,total_sz=0,sub01=0,sub23=0,ext_start=~0u,ext_cnt=0,ent_idx=~0u;
    uint pg_ent=ready(load_async(dest_root+POOL_META+mul24_u32(lane)));
    ulong m_exist=ballot(pg_ent==page),m_free=ballot(pg_ent==~0u);
    uint existing=m_exist?first(m_exist):~0u;
    uint free_ent=m_free?first(m_free):~0u;
    if(lane==0){
        if(existing==~0u){
            uint word4=ld(dest_root+hdr_off+4u);
            codec_id=word4&0xffu;
            sub_mask=(word4>>8)&0xffu;
            total_sz=ld(dest_root+hdr_off+16u);
            sub01=ld(dest_root+hdr_off+20u);
            sub23=ld(dest_root+hdr_off+24u);
            if(codec_id!=0&&total_sz>64u&&total_sz<=49152u+64u){
                uint s0=sub01&0xffffu,s1=sub01>>16,s2=sub23&0xffffu,s3=sub23>>16;
                uint aligned_tot=((s0+3u)&~3u)+((s1+3u)&~3u)+((s2+3u)&~3u)+((s3+3u)&~3u);
                ext_cnt=(aligned_tot+4095u)>>12;
                if(ext_cnt<=pool_extents){
                    ent_idx=free_ent;
                    ext_start=pool_find_extents(dest_root,pool_extents,ext_cnt);
                    while(ent_idx==~0u||ext_start==~0u){
                        uint ev=pool_evict_one(dest_root);
                        if(ev==~0u){ent_idx=~0u;ext_start=~0u;break;}
                        if(ent_idx==~0u)ent_idx=ev;
                        if(ext_start==~0u)ext_start=pool_find_extents(dest_root,pool_extents,ext_cnt);
                    }
                    if(ent_idx!=~0u&&ext_start!=~0u){
                        pool_alloc_extents(dest_root,ext_start,ext_cnt);
                        __global uchar *ent=dest_root+POOL_META+ent_idx*POOL_ENTRY_BYTES;
                        store_async(ent,page);
                        store_async(ent+4,ext_start);
                        store_async(ent+8,ext_cnt);
                        store_async(ent+12,codec_id+(sub_mask<<8)+0x10000u);
                        store_async(ent+16,sub01);
                        store_async(ent+20,sub23);
                    }
                }
            }
        }
    }
    ext_start=scalar(ext_start);ent_idx=scalar(ent_idx);
    if(ent_idx!=~0u&&ext_start!=~0u){
        sub01=scalar(sub01);sub23=scalar(sub23);
        uint dst_off=ext_start*4096u;
        for(uint w=0;w<4;w++){
            uint sw=scalar(w<2?(w==0?(sub01&0xffffu):(sub01>>16)):(w==2?(sub23&0xffffu):(sub23>>16)));
            uint words=scalar((sw+3u)>>2);
            const __global uchar *src=dest_encoded+win_slot*131072u+w*32768u;
            __global uchar *dst=pool_base+dst_off;
            uint i=lane;
            for(;i+192u<words;i+=256u){
                uint x0=load_async(src+i*4u);
                uint x1=load_async(src+(i+64u)*4u);
                uint x2=load_async(src+(i+128u)*4u);
                uint x3=load_async(src+(i+192u)*4u);
                x0=ready(x0);
                __asm volatile("":"+v"(x1),"+v"(x2),"+v"(x3):"v"(x0));
                store_async(dst+i*4u,x0);
                store_async(dst+(i+64u)*4u,x1);
                store_async(dst+(i+128u)*4u,x2);
                store_async(dst+(i+192u)*4u,x3);
            }
            for(;i<words;i+=64u)store_async(dst+i*4u,ready(load_async(src+i*4u)));
            dst_off+=scalar(words*4u);
        }
        drain();
    }
}

INLINE void adaptive_update(__global uchar *dest_root,uint win_slot,uint pool_extents,uint adaptive) {
    if(!adaptive)return;
    uint stage=state(dest_root,ADAPT_STAGE);
    if(stage>=3u){
        uint xfers=state(dest_root,TRANSFERS);
        if(state(dest_root,ACTIVE_CODEC)==0&&xfers>=state(dest_root,ADAPT_NEXT_PROBE)){
            set_state(dest_root,ADAPT_STAGE,0);
            set_state(dest_root,ACTIVE_CODEC,1u);
            set_state(dest_root,ADAPT_NEXT_PROBE,xfers+32u);
        }
        return;
    }
    uint total_sz=ld(dest_root+HEADERS+win_slot*64u+16u);
    uint thresh=pool_extents>0?53248u+64u:47186u+64u;
    if(total_sz<=thresh){
        set_state(dest_root,ADAPT_STAGE,3u);
    }else{
        uint next_stage=stage+1u;
        set_state(dest_root,ADAPT_STAGE,next_stage);
        if(next_stage==1u)set_state(dest_root,ACTIVE_CODEC,2u);
        else if(next_stage==2u)set_state(dest_root,ACTIVE_CODEC,6u);
        else{
            set_state(dest_root,ACTIVE_CODEC,0u);
            set_state(dest_root,ADAPT_NEXT_PROBE,state(dest_root,TRANSFERS)+32u);
        }
    }
}

INLINE uint enqueue_local_decode(__global uchar *dest_root,__global uchar *frames,__global uchar *pool_base,
    uint pool_idx,uint slot,uint page,uint is_demand,uint lane) {
    uint ext_start=0,meta=0,sub01=0,sub23=0,seq=0;
    if(lane==0){
        __global uchar *ent=dest_root+POOL_META+pool_idx*POOL_ENTRY_BYTES;
        ext_start=ld(ent+4);
        meta=scalar(ld(ent+12));
        sub01=ld(ent+16);
        sub23=ld(ent+20);
        if(meta<0x10000u)st(ent+12,meta+0x10000u);
        seq=state(dest_root,OCQ_SEQ);
        set_state(dest_root,OCQ_SEQ,seq+1u);
        increment(dest_root,POOL_HITS);
        increment(dest_root,LOCAL_DECODES);
    }
    ext_start=scalar(ext_start);meta=scalar(meta);sub01=scalar(sub01);sub23=scalar(sub23);seq=scalar(seq);
    uint codec_id=meta&0xffu,sub_mask=(meta>>8)&0xffu;
    if(lane<4u){
        uint w=lane;
        uint s0=sub01&0xffffu,s1=sub01>>16,s2=sub23&0xffffu,s3=sub23>>16;
        uint sw=w<2u?(w==0u?s0:s1):(w==2u?s2:s3);
        uint off=ext_start*4096u;
        if(w>=1u)off+=((s0+3u)&~3u);
        if(w>=2u)off+=((s1+3u)&~3u);
        if(w>=3u)off+=((s2+3u)&~3u);
        __global uchar *cmd=dest_root+mul_stride(w)+64u+(seq&15u)*128u;
        ulong src=(ulong)(pool_base+off);
        ulong dst=(ulong)(frames+slot*65536u+w*16384u);
        uint fl=((sub_mask>>w)&1u)+(is_demand?FLAG_HIGH_PRIO:0u)+(FLAG_PROFILE+FLAG_SKIP_CRC+FLAG_LOCAL_DECODE);
        store_async(cmd+0,seq*4u+w);
        store_async(cmd+4,2u);
        store_async(cmd+8,(uint)src);store_async(cmd+12,(uint)(src>>32));
        store_async(cmd+16,(uint)dst);store_async(cmd+20,(uint)(dst>>32));
        store_async(cmd+24,0);store_async(cmd+28,0);
        store_async(cmd+32,codec_id);
        store_async(cmd+36,sw);
        store_async(cmd+40,0);
        store_async(cmd+44,fl);
        store_async(cmd+48,0);store_async(cmd+52,0);
        store_async(cmd+56,1u);store_async(cmd+60,0);
    }
    drain();
    uint k=seq&3u;
    if(lane<4u)store_async(dest_root+mul_stride(lane)+4u,seq+1u);
    if(lane==0){
        store_async(dest_root+STATE+OCQ_INFLIGHT_PAGE+k*4u,page);
        store_async(dest_root+STATE+OCQ_INFLIGHT_SLOT+k*4u,slot);
        store_async(dest_root+STATE+OCQ_INFLIGHT_SEQ+k*4u,seq);
    }
    drain();
    return k;
}

INLINE void wait_local_decode(__global uchar *dest_root,uint k,uint lane) {
    uint pg=0,seq=0;
    if(lane==0){
        pg=ld(dest_root+STATE+OCQ_INFLIGHT_PAGE+k*4u);
        seq=ld(dest_root+STATE+OCQ_INFLIGHT_SEQ+k*4u);
    }
    pg=scalar(pg);seq=scalar(seq);
    if(pg==~0u)return;
    if(lane==0){
        for(uint w=0;w<4u;w++){
            __global uchar *cmd=dest_root+mul_stride(w)+64u+(seq&15u)*128u;
            while(ld(cmd+56)!=3u)pause();
            store_async(cmd+56,0);
        }
        store_async(dest_root+STATE+OCQ_INFLIGHT_PAGE+k*4u,~0u);
    }
    drain();
}

INLINE void wait_local_decode_pair(__global uchar *dest_root,uint k0,uint k1,uint lane) {
    for(uint i=0;i<2u;i++){
        uint k=i==0u?k0:k1;
        if(k!=~0u&&(i==0u||k1!=k0))wait_local_decode(dest_root,k,lane);
    }
}

// Every lane participates; 32 lanes write one complete descriptor in parallel.
INLINE uint enqueue_page(__global uchar *source_root,__global uchar *dest_root,
    const __global uchar *backing,__global uchar *frames,uint page,uint slot,uint helpers,
    uint stream_window,uint is_demand,uint flags_mask,uint active_codec) {
    uint lane=__builtin_amdgcn_workitem_id_x()&63;
    uint sequence=scalar(state(dest_root,TRANSFERS));
    uint win_slot=mod_win(sequence,stream_window);
    uint enc_off=win_slot*131072u;
    ulong input=(ulong)backing+(ulong)page*65536;
    ulong input_pa=ld64(source_root+PHYSICAL_PAGES+page*8);
    ulong output=(ulong)frames+(ulong)slot*65536;
    ulong output_pa=ld64(dest_root+PHYSICAL_PAGES+slot*8);
    uint fl=(is_demand?FLAG_HIGH_PRIO:0u)+FLAG_PROFILE+(flags_mask&FLAG_SKIP_CRC);
    for(uint w=0;w<4;w++){
        __global uchar *cmd=source_root+w*STRIDE+64+(sequence&15)*128;
        if(lane<32){
            uint value=ready(load_async(dest_root+TEMPLATES+w*128+lane*4));
            uint partner=shuffle(value,lane^1u);
            ulong src=input+w*16384,spa=input_pa+w*16384;
            ulong dst=output+w*16384,dpa=output_pa+w*16384;
            if(lane==0)value=sequence*4+w;
            if(lane==2)value=(uint)src;if(lane==3)value=(uint)(src>>32);
            if(lane==4||lane==6||lane==18||lane==20||lane==26||lane==30){
                ulong base64=(((ulong)partner<<32)|(ulong)value)+enc_off;
                value=(uint)base64;
            }
            if(lane==5||lane==7||lane==19||lane==21||lane==27||lane==31){
                ulong base64=(((ulong)value<<32)|(ulong)partner)+enc_off;
                value=(uint)(base64>>32);
            }
            if(lane==8)value=active_codec;
            if(lane==11)value=fl;
            if(lane==16)value=(uint)spa;if(lane==17)value=(uint)(spa>>32);
            if(lane==22)value=(uint)dst;if(lane==23)value=(uint)(dst>>32);
            if(lane==24)value=(uint)dpa;if(lane==25)value=(uint)(dpa>>32);
            if(lane==28)value=(uint)input;if(lane==29)value=(uint)(input>>32);
            store_async(cmd+lane*4,value);
        }
    }
    drain();
    sequence++;
    if(lane==0){
        store_async(dest_root+STATE+TRANSFERS,sequence);
        if(helpers)for(uint w=0;w<4;w++)store_async(source_root+w*STRIDE+4,sequence);
    }
    drain();
    if(lane==0)st(source_root+DEMAND,sequence);
    return sequence;
}

INLINE void retire_inflight(__global uchar *dest_root,__global uchar *dest_encoded,__global uchar *pool_base,
    uint win_slot,uint pool_extents,uint helpers,uint adaptive,uint lane) {
    uint seq=0,pg=~0u;
    if(lane==0){
        pg=ld(dest_root+STATE+INFLIGHT_PAGE+win_slot*4);
        seq=ld(dest_root+STATE+INFLIGHT_SEQ+win_slot*4);
        if(pg!=~0u)wait_slot(dest_root,win_slot,seq);
    }
    pg=scalar(pg);
    if(pg!=~0u){
        if(helpers){
            if(lane==0)adaptive_update(dest_root,win_slot,pool_extents,adaptive);
            if(pool_extents>0)pool_try_insert(dest_root,dest_encoded,pool_base,win_slot,pool_extents,pg,lane);
        }
        if(lane==0)st(dest_root+STATE+INFLIGHT_PAGE+win_slot*4,~0u);
    }
}

INLINE void retire_inflight_pair(__global uchar *dest_root,__global uchar *dest_encoded,__global uchar *pool_base,
    uint w0,uint w1,uint pool_extents,uint helpers,uint adaptive,uint lane) {
    for(uint i=0;i<2u;i++){
        uint w=i==0u?w0:w1;
        if(w!=~0u&&(i==0u||w1!=w0))retire_inflight(dest_root,dest_encoded,pool_base,w,pool_extents,helpers,adaptive,lane);
    }
}

__attribute__((reqd_work_group_size(64,1,1)))
__kernel void paged_consumer(__global uchar *source_root,__global uchar *dest_root,
    const __global uchar *backing,__global uchar *frames,__global uint *results,
    __global uchar *profile,
    uint accesses,uint slots,uint rounds,uint config,uint pages,uint pool_extents) {
    uint lane=__builtin_amdgcn_workitem_id_x()&63;
    uint helpers=config&1u;
    uint prefetch=(config>>1)&1u;
    uint stream_window=(config>>2)&7u;
    uint flags_mask=(config>>5)&15u;
    uint initial_codec=(config>>9)&15u;
    uint adaptive=(config>>13)&1u;
    if(stream_window==0)stream_window=1;
    __global uchar *dest_encoded=(__global uchar *)ld64(dest_root+0xe020u);
    __global uchar *pool_base=(__global uchar *)ld64(dest_root+0xe028u);
    if(lane==0){
        for(uint i=0;i<64;i++)st(dest_root+STATE+i*4,0);
        set_state(dest_root,PREVIOUS,~0u);
        set_state(dest_root,PREVIOUS2,~0u);
        set_state(dest_root,ACTIVE_CODEC,initial_codec);
        set_state(dest_root,PF_DEGREE,stream_window>1?min(2u,stream_window):1u);
        for(uint w=0;w<4;w++){
            st(dest_root+STATE+INFLIGHT_PAGE+w*4,~0u);
            st(dest_root+STATE+OCQ_INFLIGHT_PAGE+w*4,~0u);
        }
        for(uint i=0;i<slots;i++){st(dest_root+TAGS+i*4,~0u);st(dest_root+PREFETCH_FLAGS+i*4,0);}
        if(pool_extents>0){
            for(uint i=0;i<POOL_MAX_ENTRIES;i++)st(dest_root+POOL_META+i*POOL_ENTRY_BYTES,~0u);
            for(uint i=0;i<POOL_BITMAP_WORDS;i++)st(dest_root+POOL_BITMAP+i*4,0);
        }
    }
    for(uint access=0;access<accesses;access++){
        uint page=0,slot=0,action=0,pool_idx=~0u,wait_w=~0u,retire_w=~0u,ocq_wait=~0u,ocq_retire=~0u;
        __global uchar *record=profile+access*32;
        if(lane==0){
            stamp(record,clock_cycles());
            page=ld(dest_root+TRACE+access*4);
        }
        page=scalar(page);
        slot=lookup(dest_root,slots,page,lane);
        if(slot==~0u&&pool_extents>0)pool_idx=pool_lookup(dest_root,page,lane);
        if(lane==0){
            if(slot!=~0u){
                increment(dest_root,HITS);
                for(uint w=0;w<stream_window;w++){
                    if(ld(dest_root+STATE+INFLIGHT_PAGE+w*4)==page){
                        if(ld(dest_root+SLOT_READY+w*4)<ld(dest_root+STATE+INFLIGHT_SEQ+w*4))increment(dest_root,LATE);
                        wait_w=w;
                        break;
                    }
                }
                for(uint c=0;c<4u;c++){
                    if(ld(dest_root+STATE+OCQ_INFLIGHT_PAGE+c*4)==page){
                        uint oseq=ld(dest_root+STATE+OCQ_INFLIGHT_SEQ+c*4);
                        for(uint w=0;w<4u;w++){
                            if(ld(dest_root+w*STRIDE+64u+(oseq&15u)*128u+56u)!=3u){increment(dest_root,LATE);break;}
                        }
                        ocq_wait=c;
                        break;
                    }
                }
                if(ld(dest_root+PREFETCH_FLAGS+slot*4)){
                    increment(dest_root,USEFUL);st(dest_root+PREFETCH_FLAGS+slot*4,0);
                }
            }else{
                increment(dest_root,MISSES);
                if(pool_extents>0){
                    if(pool_idx!=~0u){
                        slot=victim(dest_root,slots,~0u,stream_window);
                        for(uint w=0;w<stream_window;w++){
                            if(ld(dest_root+STATE+INFLIGHT_PAGE+w*4)!=~0u&&ld(dest_root+STATE+INFLIGHT_SLOT+w*4)==slot){
                                wait_w=w;break;
                            }
                        }
                        for(uint c=0;c<4u;c++){
                            if(ld(dest_root+STATE+OCQ_INFLIGHT_PAGE+c*4)!=~0u&&ld(dest_root+STATE+OCQ_INFLIGHT_SLOT+c*4)==slot){
                                ocq_wait=c;break;
                            }
                        }
                        uint next_ocq_k=state(dest_root,OCQ_SEQ)&3u;
                        if(ld(dest_root+STATE+OCQ_INFLIGHT_PAGE+next_ocq_k*4)!=~0u)ocq_retire=next_ocq_k;
                        assign_frame(dest_root,slot,page,0);
                        action=2;
                    }else{
                        increment(dest_root,POOL_MISSES);
                    }
                }
                if(action==0){
                    slot=victim(dest_root,slots,~0u,stream_window);
                    for(uint w=0;w<stream_window;w++){
                        if(ld(dest_root+STATE+INFLIGHT_PAGE+w*4)!=~0u&&ld(dest_root+STATE+INFLIGHT_SLOT+w*4)==slot){
                            wait_w=w;break;
                        }
                    }
                    for(uint c=0;c<4u;c++){
                        if(ld(dest_root+STATE+OCQ_INFLIGHT_PAGE+c*4)!=~0u&&ld(dest_root+STATE+OCQ_INFLIGHT_SLOT+c*4)==slot){
                            ocq_wait=c;break;
                        }
                    }
                    uint next_seq=state(dest_root,TRANSFERS)+1u;
                    uint win_slot=mod_win(next_seq-1u,stream_window);
                    if(ld(dest_root+STATE+INFLIGHT_PAGE+win_slot*4)!=~0u)retire_w=win_slot;
                    assign_frame(dest_root,slot,page,0);
                    action=1;
                }
            }
        }
        slot=scalar(slot);action=scalar(action);pool_idx=scalar(pool_idx);
        wait_w=scalar(wait_w);retire_w=scalar(retire_w);ocq_wait=scalar(ocq_wait);ocq_retire=scalar(ocq_retire);
        retire_inflight_pair(dest_root,dest_encoded,pool_base,wait_w,retire_w,pool_extents,helpers,adaptive,lane);
        wait_local_decode_pair(dest_root,ocq_wait,ocq_retire,lane);
        if(action==2){
            uint ocq_k=enqueue_local_decode(dest_root,frames,pool_base,pool_idx,slot,page,1u,lane);
            wait_local_decode(dest_root,ocq_k,lane);
        }else if(action==1){
            uint active_codec=scalar(state(dest_root,ACTIVE_CODEC));
            uint sequence=enqueue_page(source_root,dest_root,backing,frames,page,slot,helpers,stream_window,1u,flags_mask,active_codec);
            uint win_slot=mod_win(sequence-1u,stream_window);
            if(lane==0)wait_slot(dest_root,win_slot,sequence);
            if(helpers){
                if(lane==0)adaptive_update(dest_root,win_slot,pool_extents,adaptive);
                if(pool_extents>0)pool_try_insert(dest_root,dest_encoded,pool_base,win_slot,pool_extents,page,lane);
            }
        }
        if(lane==0)stamp(record+8,clock_cycles());

        if(prefetch){
            int delta=0;uint deg=0;
            if(lane==0){
                delta=stride_update(dest_root,page);
                if(access>0&&(access&7u)==0u){
                    uint d_use=state(dest_root,USEFUL)-state(dest_root,PF_LAST_USEFUL);
                    uint d_unu=state(dest_root,UNUSED)-state(dest_root,PF_LAST_UNUSED);
                    uint d_lat=state(dest_root,LATE)-state(dest_root,PF_LAST_LATE);
                    uint d_iss=state(dest_root,ISSUED)-state(dest_root,PF_LAST_ISSUED);
                    uint cong=ld(dest_root+CONGESTION)&0xffu;
                    uint cur_d=state(dest_root,PF_DEGREE);
                    if(d_iss>0){
                        if(d_unu*4u>d_iss||cong>=16u)cur_d=cur_d>0?cur_d-1u:0u;
                        else if(d_use*4u>=d_iss*3u&&d_lat>0&&cong<16u)cur_d=min(stream_window,cur_d+1u);
                    }
                    set_state(dest_root,PF_DEGREE,cur_d);
                    set_state(dest_root,PF_LAST_USEFUL,state(dest_root,USEFUL));
                    set_state(dest_root,PF_LAST_UNUSED,state(dest_root,UNUSED));
                    set_state(dest_root,PF_LAST_LATE,state(dest_root,LATE));
                    set_state(dest_root,PF_LAST_ISSUED,state(dest_root,ISSUED));
                }
                deg=state(dest_root,PF_DEGREE);
                if(deg>=slots)deg=slots-1u;
            }
            delta=(int)scalar((uint)delta);deg=scalar(deg);
            if(delta!=0&&deg>0&&access+1<accesses){
                for(uint k=1;k<=deg;k++){
                    int next_pg=(int)page+(int)k*delta;
                    if(next_pg<0||next_pg>=(int)pages)break;
                    uint pf_action=0,pf_slot=0,pf_pool=~0u,pf_wait=~0u,pf_retire=~0u,pf_ocq_wait=~0u,pf_ocq_retire=~0u;
                    uint pf_hit=lookup(dest_root,slots,(uint)next_pg,lane);
                    if(pf_hit==~0u&&pool_extents>0)pf_pool=pool_lookup(dest_root,(uint)next_pg,lane);
                    if(lane==0){
                        if(pf_hit==~0u){
                            if(pf_pool!=~0u){
                                pf_slot=victim(dest_root,slots,slot,stream_window);
                                for(uint w=0;w<stream_window;w++){
                                    if(ld(dest_root+STATE+INFLIGHT_PAGE+w*4)!=~0u&&ld(dest_root+STATE+INFLIGHT_SLOT+w*4)==pf_slot){
                                        pf_wait=w;break;
                                    }
                                }
                                for(uint c=0;c<4u;c++){
                                    if(ld(dest_root+STATE+OCQ_INFLIGHT_PAGE+c*4)!=~0u&&ld(dest_root+STATE+OCQ_INFLIGHT_SLOT+c*4)==pf_slot){
                                        pf_ocq_wait=c;break;
                                    }
                                }
                                uint next_ocq_k=state(dest_root,OCQ_SEQ)&3u;
                                if(ld(dest_root+STATE+OCQ_INFLIGHT_PAGE+next_ocq_k*4)!=~0u)pf_ocq_retire=next_ocq_k;
                                assign_frame(dest_root,pf_slot,(uint)next_pg,1u);
                                increment(dest_root,ISSUED);
                                pf_action=2;
                            }else{
                                uint next_seq=state(dest_root,TRANSFERS)+1u;
                                uint win_slot=mod_win(next_seq-1u,stream_window);
                                if(ld(dest_root+STATE+INFLIGHT_PAGE+win_slot*4)!=~0u)pf_retire=win_slot;
                                pf_slot=victim(dest_root,slots,slot,stream_window);
                                for(uint w=0;w<stream_window;w++){
                                    if(w!=pf_retire&&ld(dest_root+STATE+INFLIGHT_PAGE+w*4)!=~0u&&ld(dest_root+STATE+INFLIGHT_SLOT+w*4)==pf_slot){
                                        pf_wait=w;break;
                                    }
                                }
                                for(uint c=0;c<4u;c++){
                                    if(ld(dest_root+STATE+OCQ_INFLIGHT_PAGE+c*4)!=~0u&&ld(dest_root+STATE+OCQ_INFLIGHT_SLOT+c*4)==pf_slot){
                                        pf_ocq_wait=c;break;
                                    }
                                }
                                assign_frame(dest_root,pf_slot,(uint)next_pg,1u);
                                increment(dest_root,ISSUED);
                                pf_action=1;
                            }
                        }
                    }
                    pf_action=scalar(pf_action);pf_slot=scalar(pf_slot);pf_pool=scalar(pf_pool);
                    pf_wait=scalar(pf_wait);pf_retire=scalar(pf_retire);pf_ocq_wait=scalar(pf_ocq_wait);pf_ocq_retire=scalar(pf_ocq_retire);
                    retire_inflight_pair(dest_root,dest_encoded,pool_base,pf_wait,pf_retire,pool_extents,helpers,adaptive,lane);
                    wait_local_decode_pair(dest_root,pf_ocq_wait,pf_ocq_retire,lane);
                    if(pf_action==2){
                        enqueue_local_decode(dest_root,frames,pool_base,pf_pool,pf_slot,(uint)next_pg,0u,lane);
                    }else if(pf_action==1){
                        uint active_codec=scalar(state(dest_root,ACTIVE_CODEC));
                        uint sequence=enqueue_page(source_root,dest_root,backing,frames,(uint)next_pg,pf_slot,helpers,stream_window,0u,flags_mask,active_codec);
                        uint win_slot=mod_win(sequence-1u,stream_window);
                        if(lane==0){
                            st(dest_root+STATE+INFLIGHT_PAGE+win_slot*4,(uint)next_pg);
                            st(dest_root+STATE+INFLIGHT_SLOT+win_slot*4,pf_slot);
                            st(dest_root+STATE+INFLIGHT_SEQ+win_slot*4,sequence);
                        }
                    }
                }
            }
        }
        if(lane==0)stamp(record+16,clock_cycles());
        uint acc=lane+1;
        for(uint step=0;step<256;step++)acc=((acc<<5)|(acc>>27))+ld(frames+slot*65536+step*256+lane*4);
        for(uint r=0;r<rounds;r++)acc=((acc<<5)|(acc>>27))*1664525u+1013904223u;
        st((__global uchar *)(results+access*64+lane),acc);
        if(lane==0)stamp(record+24,clock_cycles());
    }
    for(uint w=0;w<stream_window;w++){
        retire_inflight(dest_root,dest_encoded,pool_base,w,pool_extents,helpers,adaptive,lane);
    }
    for(uint k=0;k<4u;k++){
        wait_local_decode(dest_root,k,lane);
    }
    if(lane==0){
        wait_page(dest_root,state(dest_root,TRANSFERS));
        for(uint i=0;i<slots;i++)if(ld(dest_root+PREFETCH_FLAGS+i*4))increment(dest_root,UNUSED);
        st(source_root+DEMAND,state(dest_root,TRANSFERS)|0x80000000u);
    }
}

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
