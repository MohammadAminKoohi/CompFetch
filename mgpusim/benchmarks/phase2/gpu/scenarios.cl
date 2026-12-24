#define INLINE static inline __attribute__((always_inline))
INLINE uint ld(const __global uchar *p) {uint x;__asm volatile("flat_load_dword %0, %1 glc\n\ts_waitcnt vmcnt(0)":"=v"(x):"v"(p):"memory");return x;}
INLINE void st(__global uchar *p,uint x) {__asm volatile("flat_store_dword %0, %1 glc\n\ts_waitcnt vmcnt(0)"::"v"(p),"v"(x):"memory");}
INLINE uint load_async(const __global uchar *p) {uint x;__asm volatile("flat_load_dword %0, %1 glc":"=v"(x):"v"(p):"memory");return x;}
INLINE uint ready(uint x) {uint y;__asm volatile("s_waitcnt vmcnt(0)\n\tv_mov_b32 %0, %1":"=v"(y):"v"(x));return y;}
INLINE void store_async(__global uchar *p,uint x) {__asm volatile("flat_store_dword %0, %1 glc"::"v"(p),"v"(x):"memory");}
INLINE uint4 load4_async(const __global uchar *p) {uint4 x;__asm volatile("flat_load_dwordx4 %0, %1 glc":"=v"(x):"v"(p):"memory");return x;}
INLINE uint4 ready4(uint4 x) {uint4 y;__asm volatile("s_waitcnt vmcnt(0)\n\tv_mov_b32 %0, %1":"=v"(y):"v"(x));return y;}
INLINE void store4_async(__global uchar *p,uint4 x) {__asm volatile("flat_store_dwordx4 %0, %1 glc"::"v"(p),"v"(x):"memory");}
INLINE void drain(void) {__asm volatile("s_waitcnt vmcnt(0) lgkmcnt(0)");}
INLINE void lds_fence(void) {__asm volatile("s_waitcnt lgkmcnt(0)":::"memory");}
INLINE ulong ballot(uint pred) {ulong mask;__asm("v_cmp_ne_u32_e64 %0, 0, %1":"=s"(mask):"v"(pred));return mask;}
INLINE uint first(ulong mask) {uint n;__asm("s_ff1_i32_b64 %0, %1":"=s"(n):"s"(mask):"scc");return n;}
INLINE uint shuffle(uint v,uint lane) {return __builtin_amdgcn_ds_bpermute(lane*4,v);}
INLINE uint mul_stride(uint x) {uint b,r;__asm("v_lshlrev_b32 %0, 11, %2\n\tv_lshlrev_b32 %1, 6, %2\n\tv_add_u32 %0, vcc, %0, %1":"=&v"(r),"=&v"(b):"v"(x):"vcc");return r;}
INLINE uint scalar(uint x) {return __builtin_amdgcn_readfirstlane(x);}
INLINE uint lget(const __local uint *a,uint i) {return scalar(a[i]);}
INLINE ulong ld64(const __global uchar *p) {return (ulong)ld(p)|((ulong)ld(p+4)<<32);}
INLINE void pause(void) {__builtin_amdgcn_s_sleep(1);}
INLINE ulong clock_cycles(void) {ulong value;__asm volatile("s_memtime %0\n\ts_waitcnt lgkmcnt(0)":"=s"(value)::"memory");return value;}
INLINE void stamp(__global uchar *p,ulong value) {store_async(p,(uint)value);store_async(p+4,(uint)(value>>32));}

#define DEMAND 0xe000u
#define READY 0xe004u
#define CONGESTION 0xe008u
#define SLOT_READY 0xe010u
#define TAGS 0xe100u
#define TRACE 0xd000u
#define PHYSICAL_PAGES 0xc000u
#define TEMPLATES 0x9000u
#define HEADERS 0x4200u
#define STATE 0xe300u

// Word indices inside __local uint lstate[64] (indices 0..19 mirror dest_root+STATE for host D2H).
#define MISSES 0u
#define HITS 1u
#define EVICTIONS 2u
#define TRANSFERS 3u
#define ISSUED 4u
#define USEFUL 5u
#define LATE 6u
#define UNUSED 7u
#define PENDING 8u
#define POOL_HITS 9u
#define PREVIOUS 10u
#define DELTA 11u
#define CONFIDENCE 12u
#define VICTIM 13u
#define POOL_MISSES 14u
#define POOL_EVICTIONS 15u
#define LOCAL_DECODES 16u
#define POOL_CLOCK 17u
#define OCQ_SEQ 18u
#define PF_DEGREE 19u
#define PF_LAST_USEFUL 20u
#define PF_LAST_UNUSED 21u
#define PF_LAST_LATE 22u
#define PF_LAST_ISSUED 23u
#define ACTIVE_CODEC 24u
#define ADAPT_STAGE 25u
#define ADAPT_NEXT_PROBE 26u
#define PREVIOUS2 27u
#define DELTA2 28u
#define CONFIDENCE2 29u
#define ACTIVE_SLOTS 30u
#define EFF_POOL_EXT 31u
#define INFLIGHT_PAGE 32u
#define INFLIGHT_SLOT 36u
#define INFLIGHT_SEQ 40u
#define INFLIGHT_PF 44u
#define OCQ_INFLIGHT_PAGE 48u
#define OCQ_INFLIGHT_SLOT 52u
#define OCQ_INFLIGHT_SEQ 56u
#define POOL_RECLAIMED 60u
#define POOL_LAST_ENT 61u
#define VICTIM_LAST 62u
#define SAVED_CODEC 63u
#define SAVED_COMP_CYC 64u
#define SAVED_DEC_CYC 65u

#define POOL_MAX_ENTRIES 64u
#define POOL_BITMAP_WORDS 128u

#define FLAG_HIGH_PRIO 2u
#define FLAG_PROFILE 4u
#define FLAG_SKIP_CRC 8u
#define FLAG_LOCAL_DECODE 16u

INLINE uint mod_win(uint x,uint w) {
    if(w==1u)return 0u;
    if(w==2u)return x&1u;
    if(w==4u)return x&3u;
    return x%3u;
}
INLINE __global uchar *frame_va(__global uchar *frames,__global uchar *pool_base,uint base_slots,uint slot) {
    return slot<base_slots?(frames+slot*65536u):(pool_base+(slot-base_slots)*65536u);
}
INLINE void wait_slot(const __global uchar *root,uint win_slot,uint sequence) {
    while(ld(root+SLOT_READY+win_slot*4u)<sequence)pause();
}
INLINE void wait_page(const __global uchar *root,uint sequence) {while(ld(root+READY)<sequence)pause();}
INLINE uint lookup(const __local uint *ltags,uint slots,uint page,uint lane) {
    uint tag=lane<slots?ltags[lane]:~0u;
    ulong m=ballot(lane<slots&&tag==page);
    return m?first(m):~0u;
}
INLINE uint find_inflight_page(const __local uint *lstate,uint stream_window,uint page,uint lane) {
    uint pg=lane<stream_window?lstate[INFLIGHT_PAGE+lane]:~0u;
    ulong m=ballot(lane<stream_window&&pg==page);
    return m?first(m):~0u;
}
INLINE uint find_inflight_slot(const __local uint *lstate,uint stream_window,uint slot,uint skip_w,uint lane) {
    uint pg=lane<stream_window?lstate[INFLIGHT_PAGE+lane]:~0u;
    uint sl=lane<stream_window?lstate[INFLIGHT_SLOT+lane]:~0u;
    ulong m=ballot(lane<stream_window&&lane!=skip_w&&pg!=~0u&&sl==slot);
    return m?first(m):~0u;
}
INLINE uint find_ocq_page(const __local uint *lstate,uint page,uint lane) {
    uint pg=lane<4u?lstate[OCQ_INFLIGHT_PAGE+lane]:~0u;
    ulong m=ballot(lane<4u&&pg==page);
    return m?first(m):~0u;
}
INLINE uint find_ocq_slot(const __local uint *lstate,uint slot,uint lane) {
    uint pg=lane<4u?lstate[OCQ_INFLIGHT_PAGE+lane]:~0u;
    uint sl=lane<4u?lstate[OCQ_INFLIGHT_SLOT+lane]:~0u;
    ulong m=ballot(lane<4u&&pg!=~0u&&sl==slot);
    return m?first(m):~0u;
}
INLINE ulong shr64_s(ulong mask,uint sh) {ulong out;__asm("s_lshr_b64 %0, %1, %2":"=s"(out):"s"(mask),"s"(scalar(sh)):"scc");return out;}
INLINE uint victim_wave(__local uint *lstate,const __local uint *ltags,__local uint *lref,uint slots,uint protect,uint stream_window,uint lane) {
    uint start=lget(lstate,VICTIM);
    if(start>=slots)start=0u;
    uint wp=lane<stream_window?lstate[INFLIGHT_PAGE+lane]:~0u;
    uint ws=lane<stream_window?lstate[INFLIGHT_SLOT+lane]:~0u;
    uint cp=lane<4u?lstate[OCQ_INFLIGHT_PAGE+lane]:~0u;
    uint cs=lane<4u?lstate[OCQ_INFLIGHT_SLOT+lane]:~0u;
    uint w_busy=(wp!=~0u)?ws:~0u;
    uint c_busy=(cp!=~0u)?cs:~0u;
    uint w0=scalar(shuffle(w_busy,0u)),w1=scalar(shuffle(w_busy,1u));
    uint w2=scalar(shuffle(w_busy,2u)),w3=scalar(shuffle(w_busy,3u));
    uint c0=scalar(shuffle(c_busy,0u)),c1=scalar(shuffle(c_busy,1u));
    uint c2=scalar(shuffle(c_busy,2u)),c3=scalar(shuffle(c_busy,3u));
    uint busy=(lane==protect||lane==w0||lane==w1||lane==w2||lane==w3||lane==c0||lane==c1||lane==c2||lane==c3);
    uint free_cand=(lane<slots&&!busy);
    ulong free_mask=ballot(free_cand);
    uint slot=start;
    uint used_bimodal=0u;
    if(free_mask!=0ul){
        uint tag=lane<slots?ltags[lane]:~0u;
        ulong empty_mask=ballot(free_cand&&tag==~0u);
        if(empty_mask!=0ul){
            ulong hi=shr64_s(empty_mask,start);
            slot=hi!=0ul?(start+first(hi)):first(empty_mask);
        }else{
            // Scan-resistant Bimodal CLOCK matching pool_evict_one():
            // during sequential scans (CONFIDENCE==2), evict the most recently
            // inserted cold (ref==0) free slot 15/16 of the time.
            uint last_s=lget(lstate,VICTIM_LAST);
            uint evs=lget(lstate,EVICTIONS);
            if(lget(lstate,CONFIDENCE)==2u&&((evs+1u)&15u)!=0u){
                if(last_s<slots){
                    ulong last_mask=ballot(lane==last_s&&free_cand);
                    if(last_mask!=0ul&&lget(lref,last_s)==0u){
                        slot=last_s;
                        used_bimodal=1u;
                    }
                }
                // If last_s is protected or in-flight (e.g., prefetch k=2 behind k=1),
                // scan backward from start-1 to evict the MRU cold free slot instead
                // of falling back to FIFO and thrashing pinned loop-reused pages.
                if(!used_bimodal){
                    uint fslot=0u,found=0u;
                    if(lane==0){
                        for(uint step=1u;step<=slots;step++){
                            uint idx=(start>=step)?(start-step):(start+slots-step);
                            uint is_busy=(idx==protect||idx==w0||idx==w1||idx==w2||idx==w3||idx==c0||idx==c1||idx==c2||idx==c3);
                            if(!is_busy&&lref[idx]==0u){
                                fslot=idx;
                                found=1u;
                                break;
                            }
                        }
                    }
                    if(scalar(found)!=0u){
                        slot=scalar(fslot);
                        used_bimodal=1u;
                    }
                }
            }
            if(!used_bimodal){
                uint ref=lane<slots?lref[lane]:1u;
                ulong cold_mask=ballot(free_cand&&ref==0u);
                if(cold_mask!=0ul){
                    ulong hi=shr64_s(cold_mask,start);
                    slot=hi!=0ul?(start+first(hi)):first(cold_mask);
                    uint s_slot=scalar(slot);
                    uint dist_slot=scalar(s_slot>=start?(s_slot-start):(slots-start+s_slot));
                    uint dist_lane=lane>=start?(lane-start):(slots-start+lane);
                    if(free_cand&&dist_lane<dist_slot&&ref!=0u)lref[lane]=0u;
                }else{
                    if(free_cand&&ref!=0u)lref[lane]=0u;
                    ulong hi=shr64_s(free_mask,start);
                    slot=hi!=0ul?(start+first(hi)):first(free_mask);
                }
            }
        }
    }else if(slot==protect){
        slot++;if(slot==slots)slot=0u;
    }
    if(lane==0){
        uint s_slot=scalar(slot);
        if(lget(lstate,VICTIM_LAST)==s_slot)lstate[VICTIM_LAST]=~0u;
        if(!used_bimodal){
            uint next=s_slot+1u;if(next==slots)next=0u;
            lstate[VICTIM]=next;
        }
    }
    return scalar(slot);
}
INLINE void assign_frame(__local uint *lstate,__local uint *ltags,__local uint *lpf,__local uint *lref,uint slot,uint page,uint speculative) {
    if(lget(ltags,slot)!=~0u)lstate[EVICTIONS]=lget(lstate,EVICTIONS)+1u;
    if(lget(lpf,slot))lstate[UNUSED]=lget(lstate,UNUSED)+1u;
    ltags[slot]=page;
    lpf[slot]=speculative;
    lref[slot]=scalar((lget(lstate,CONFIDENCE)==2u)?0u:1u);
    lstate[VICTIM_LAST]=slot;
}

// 2-way stride predictor; returns stride delta if active_conf == 2, else 0.
INLINE int stride_update(__local uint *lstate,uint page) {
    uint prev0=lget(lstate,PREVIOUS),conf0=lget(lstate,CONFIDENCE);
    int delta0=(int)lget(lstate,DELTA);
    if(prev0==~0u){
        lstate[PREVIOUS]=page;lstate[DELTA]=0;lstate[CONFIDENCE]=0;
        return 0;
    }
    int d0=(int)page-(int)prev0;
    if(d0!=0&&d0==delta0){
        conf0=conf0<2u?conf0+1u:2u;
        lstate[PREVIOUS]=page;lstate[CONFIDENCE]=conf0;
        return conf0==2u?d0:0;
    }
    uint prev1=lget(lstate,PREVIOUS2),conf1=lget(lstate,CONFIDENCE2);
    int delta1=(int)lget(lstate,DELTA2);
    int d1=prev1!=~0u?(int)page-(int)prev1:0;
    if(prev1!=~0u&&d1!=0&&d1==delta1){
        conf1=conf1<2u?conf1+1u:2u;
        lstate[PREVIOUS2]=page;lstate[CONFIDENCE2]=conf1;
        return conf1==2u?d1:0;
    }
    if(conf0==2u){
        lstate[PREVIOUS2]=page;lstate[DELTA2]=(uint)d1;
        lstate[CONFIDENCE2]=d1!=0?1u:0u;
    }else{
        lstate[PREVIOUS]=page;lstate[DELTA]=(uint)d0;
        lstate[CONFIDENCE]=d0!=0?1u:0u;
    }
    return 0;
}

INLINE uint pool_lookup(const __local uint *pm_page,uint page,uint lane) {
    uint pg=pm_page[lane];
    ulong m=ballot(pg==page);
    return m?first(m):~0u;
}
INLINE void pool_update_extents(__local uint *lpool_bmp,uint start,uint count,uint set_bits) {
    start=scalar(start);count=scalar(count);set_bits=scalar(set_bits);
    if(count==0u)return;
    uint end=start+count;
    uint first_w=start>>5u,last_w=(end-1u)>>5u;
    for(uint wi=first_w;wi<=last_w;wi++){
        uint s_wi=scalar(wi);
        uint lo=scalar((s_wi==first_w)?(start&31u):0u);
        uint hi=scalar((s_wi==last_w)?((end-1u)&31u):31u);
        uint nbits=scalar(hi-lo+1u);
        uint mask=scalar((nbits==32u)?~0u:(((1u<<nbits)-1u)<<lo));
        uint w=lget(lpool_bmp,s_wi);
        uint nw=scalar(set_bits?(w|mask):(w&~mask));
        lpool_bmp[s_wi]=nw;
    }
}
INLINE uint pool_find_extents(const __local uint *lpool_bmp,uint pool_extents,uint count) {
    pool_extents=scalar(pool_extents);count=scalar(count);
    uint run=0u,start=0u;
    uint words=(pool_extents+31u)>>5u;
    for(uint wi=0u;wi<words;wi++){
        uint w=lget(lpool_bmp,wi);
        if(w==~0u){run=0u;continue;}
        uint base=wi<<5u;
        uint rem=scalar(pool_extents-base);
        uint lim=scalar(rem<32u?rem:32u);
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
// Scan-resistant Bimodal CLOCK replacement: during sequential scans (conf==2),
// prefer evicting the most recently inserted cold (ref==0) entry 15/16 of the time
// so loop-reused working sets stay pinned in HBM instead of scan-thrashing.
INLINE uint pool_evict_one(__local uint *lstate,__local uint *pm_page,__local uint *pm_start,
    __local uint *pm_cnt,__local uint *pm_meta,__local uint *lpool_bmp,uint need_ext) {
    need_ext=scalar(need_ext);
    uint last_ent=lget(lstate,POOL_LAST_ENT);
    uint evs=lget(lstate,POOL_EVICTIONS);
    if(lget(lstate,CONFIDENCE)==2u&&((evs+1u)&15u)!=0u&&last_ent<POOL_MAX_ENTRIES&&lget(pm_page,last_ent)!=~0u){
        uint meta=lget(pm_meta,last_ent);
        if(meta<0x10000u&&lget(pm_cnt,last_ent)>=need_ext){
            pool_update_extents(lpool_bmp,lget(pm_start,last_ent),lget(pm_cnt,last_ent),0u);
            pm_page[last_ent]=~0u;
            lstate[POOL_EVICTIONS]=evs+1u;
            lstate[POOL_LAST_ENT]=~0u;
            return last_ent;
        }
    }
    uint hand=lget(lstate,POOL_CLOCK);
    for(uint k=0;k<POOL_MAX_ENTRIES*2u;k++){
        uint pg=lget(pm_page,hand);
        if(pg!=~0u){
            uint meta=lget(pm_meta,hand);
            if(meta>=0x10000u){
                pm_meta[hand]=meta-0x10000u;
            }else{
                pool_update_extents(lpool_bmp,lget(pm_start,hand),lget(pm_cnt,hand),0u);
                pm_page[hand]=~0u;
                lstate[POOL_EVICTIONS]=evs+1u;
                if(last_ent==hand)lstate[POOL_LAST_ENT]=~0u;
                uint next=hand+1u;if(next==POOL_MAX_ENTRIES)next=0u;
                lstate[POOL_CLOCK]=next;
                return hand;
            }
        }
        hand++;if(hand==POOL_MAX_ENTRIES)hand=0u;
    }
    return ~0u;
}

INLINE void pool_try_insert(__global uchar *dest_root,__global uchar *dest_encoded,__global uchar *pool_base,
    __local uint *lstate,__local uint *pm_page,__local uint *pm_start,__local uint *pm_cnt,
    __local uint *pm_meta,__local uint *pm_sub01,__local uint *pm_sub23,__local uint *lpool_bmp,
    uint win_slot,uint pool_extents,uint page,uint lane) {
    win_slot=scalar(win_slot);
    uint hdr_off=HEADERS+win_slot*64u;
    uint codec_id=0,sub_mask=0,total_sz=0,sub01=0,sub23=0,ext_start=~0u,ext_cnt=0,ent_idx=~0u;
    uint pg_ent=pm_page[lane];
    ulong m_exist=ballot(pg_ent==page),m_free=ballot(pg_ent==~0u);
    uint existing=m_exist?first(m_exist):~0u;
    uint free_ent=m_free?first(m_free):~0u;
    if(lane==0){
        if(existing==~0u){
            uint word4=load_async(dest_root+hdr_off+4u);
            total_sz=load_async(dest_root+hdr_off+16u);
            sub01=load_async(dest_root+hdr_off+20u);
            sub23=load_async(dest_root+hdr_off+24u);
            word4=scalar(ready(word4));
            total_sz=scalar(total_sz);sub01=scalar(sub01);sub23=scalar(sub23);
            codec_id=word4&0xffu;
            sub_mask=(word4>>8)&0xffu;
            if(codec_id!=0&&total_sz>64u&&total_sz<=49152u+64u){
                uint s0=sub01&0xffffu,s1=sub01>>16,s2=sub23&0xffffu,s3=sub23>>16;
                uint aligned_tot=((s0+15u)&~15u)+((s1+15u)&~15u)+((s2+15u)&~15u)+((s3+15u)&~15u);
                ext_cnt=(aligned_tot+4095u)>>12;
                if(ext_cnt<=pool_extents){
                    ent_idx=free_ent;
                    ext_start=pool_find_extents(lpool_bmp,pool_extents,ext_cnt);
                    while(ent_idx==~0u||ext_start==~0u){
                        uint ev=pool_evict_one(lstate,pm_page,pm_start,pm_cnt,pm_meta,lpool_bmp,ext_cnt);
                        if(ev==~0u){ent_idx=~0u;ext_start=~0u;break;}
                        if(ent_idx==~0u)ent_idx=ev;
                        if(ext_start==~0u)ext_start=pool_find_extents(lpool_bmp,pool_extents,ext_cnt);
                    }
                    if(ent_idx!=~0u&&ext_start!=~0u){
                        pool_update_extents(lpool_bmp,ext_start,ext_cnt,1u);
                        uint ref_bit=scalar((lget(lstate,CONFIDENCE)==2u)?0u:0x10000u);
                        uint meta_val=scalar(codec_id+(sub_mask<<8)+ref_bit);
                        pm_page[ent_idx]=page;
                        pm_start[ent_idx]=ext_start;
                        pm_cnt[ent_idx]=ext_cnt;
                        pm_meta[ent_idx]=meta_val;
                        pm_sub01[ent_idx]=sub01;
                        pm_sub23[ent_idx]=sub23;
                        lstate[POOL_LAST_ENT]=ent_idx;
                    }
                }
            }
        }
    }
    lds_fence();
    ext_start=scalar(ext_start);ent_idx=scalar(ent_idx);
    if(ent_idx!=~0u&&ext_start!=~0u){
        sub01=scalar(sub01);sub23=scalar(sub23);
        uint dst_off=scalar(ext_start*4096u);
        for(uint w=0u;w<4u;w++){
            uint sw=scalar(w<2u?(w==0u?(sub01&0xffffu):(sub01>>16)):(w==2u?(sub23&0xffffu):(sub23>>16)));
            uint qwords=scalar((sw+15u)>>4);
            const __global uchar *src=dest_encoded+scalar(win_slot*65536u+w*16384u);
            __global uchar *dst=pool_base+dst_off;
            for(uint base=0u;base<qwords;base+=256u){
                uint i0=base+lane,i1=i0+64u,i2=i0+128u,i3=i0+192u;
                uint4 x0=(uint4)(0u),x1=(uint4)(0u),x2=(uint4)(0u),x3=(uint4)(0u);
                if(i0<qwords)x0=load4_async(src+i0*16u);
                if(i1<qwords)x1=load4_async(src+i1*16u);
                if(i2<qwords)x2=load4_async(src+i2*16u);
                if(i3<qwords)x3=load4_async(src+i3*16u);
                drain();
                if(i0<qwords)store4_async(dst+i0*16u,x0);
                if(i1<qwords)store4_async(dst+i1*16u,x1);
                if(i2<qwords)store4_async(dst+i2*16u,x2);
                if(i3<qwords)store4_async(dst+i3*16u,x3);
            }
            dst_off=scalar(dst_off+qwords*16u);
        }
        drain();
    }
}

INLINE void wait_local_decode(__global uchar *dest_root,__local uint *lstate,uint k,uint count_late,uint lane) {
    uint pg=lget(lstate,OCQ_INFLIGHT_PAGE+k);
    if(pg==~0u)return;
    uint seq=lget(lstate,OCQ_INFLIGHT_SEQ+k);
    uint cmd_off=scalar(64u+(seq&15u)*128u+56u);
    __global uchar *p=dest_root+mul_stride(lane)+cmd_off;
    uint v=3u;
    if(lane<4u)v=load_async(p);
    v=ready(v);
    if(ballot(lane<4u&&v!=3u)!=0){
        if(count_late&&lane==0)lstate[LATE]=lget(lstate,LATE)+1u;
        for(;;){
            pause();
            v=3u;
            if(lane<4u)v=load_async(p);
            v=ready(v);
            if(ballot(lane<4u&&v!=3u)==0)break;
        }
    }
    if(lane==0)lstate[OCQ_INFLIGHT_PAGE+k]=~0u;
    lds_fence();
}

INLINE void wait_local_decode_pair(__global uchar *dest_root,__local uint *lstate,uint k0,uint k1,uint late0,uint lane) {
    for(uint i=0;i<2u;i++){
        uint k=i==0u?k0:k1;
        uint cl=i==0u?late0:0u;
        if(k!=~0u&&(i==0u||k1!=k0))wait_local_decode(dest_root,lstate,k,cl,lane);
    }
}

INLINE uint read_max_decode_cyc(__global uchar *dest_root,uint page_seq,uint lane) {
    uint base_ser=(page_seq<<2)&63u;
    uint d=0u;
    if(lane<4u){
        uint off=0xf000u+(((base_ser+lane)&63u)<<6);
        uint b0=load_async(dest_root+off);
        uint b1=load_async(dest_root+off+4u);
        uint e0=load_async(dest_root+off+8u);
        uint e1=load_async(dest_root+off+12u);
        b0=ready(b0);
        __asm volatile("":"+v"(b1),"+v"(e0),"+v"(e1):"v"(b0));
        if(e1>b1||(e1==b1&&e0>b0))d=e0-b0;
    }
    d=max(d,shuffle(d,lane^2u));
    d=max(d,shuffle(d,lane^1u));
    return scalar(d);
}
INLINE void adaptive_reclaim_pool(__global uchar *dest_root,__local uint *lstate,__local uint *ltags,
    __local uint *pm_page,__local uint *lpool_bmp,
    uint base_slots,uint orig_pool_extents,uint lane) {
    if(orig_pool_extents>=16u&&lget(lstate,POOL_RECLAIMED)==0u){
        for(uint k=0;k<4u;k++)wait_local_decode(dest_root,lstate,k,0u,lane);
        pm_page[lane]=~0u;
        lpool_bmp[lane]=0u;
        lpool_bmp[lane+64u]=0u;
        if(lane==0){
            uint reclaimed=scalar(orig_pool_extents>>4u);
            uint new_slots=scalar(base_slots+reclaimed);
            if(new_slots>64u)new_slots=64u;
            lstate[ACTIVE_SLOTS]=new_slots;
            lstate[EFF_POOL_EXT]=0u;
            lstate[POOL_RECLAIMED]=1u;
            lstate[POOL_LAST_ENT]=~0u;
            uint cur_v=lget(lstate,VICTIM);
            if(cur_v<base_slots&&lget(ltags,cur_v)!=~0u)lstate[VICTIM]=base_slots;
        }
        lds_fence();
    }
}
// Adaptive admission with s_memtime net-cycle profitability gate and Elastic
// Pool-to-Frame Reclamation:
// - Stages 0..2 probe Zero-Mask (1) -> BDI (2) -> FP-Plane (6) by compressed size.
// - Stage 4 measures warm compressed RTT (s_memtime) and decode cycles (0xf000),
//   then runs one raw Bypass (0) calibration transfer (Stage 5).
// - Bypass + Elastic Reclamation triggers whenever compressed size exceeds the
//   threshold OR measured T_comp > T_raw_bypass (net-cycle unprofitable).
INLINE void adaptive_update(__global uchar *dest_root,__local uint *lstate,__local uint *ltags,__local uint *lpf,__local uint *lref,
    __local uint *pm_page,__local uint *lpool_bmp,
    uint win_slot,uint base_slots,uint orig_pool_extents,uint adaptive,uint protect_slot,
    uint xfer_cyc,uint page_seq,uint lane) {
    if(!adaptive)return;
    uint stage=lget(lstate,ADAPT_STAGE);
    if(stage==3u){
        if(lane==0){
            uint xfers=lget(lstate,TRANSFERS);
            if(lget(lstate,ACTIVE_CODEC)==0u&&xfers>=lget(lstate,ADAPT_NEXT_PROBE)){
                lstate[ADAPT_STAGE]=0u;
                lstate[ACTIVE_CODEC]=1u;
                lstate[ADAPT_NEXT_PROBE]=xfers+32u;
            }
        }
        lds_fence();
        return;
    }
    if(stage==4u){
        if(xfer_cyc==0u)return;
        uint dec_cyc=read_max_decode_cyc(dest_root,page_seq,lane);
        if(lane==0){
            lstate[SAVED_COMP_CYC]=xfer_cyc;
            lstate[SAVED_DEC_CYC]=dec_cyc;
            lstate[ACTIVE_CODEC]=0u;
            lstate[ADAPT_STAGE]=5u;
        }
        lds_fence();
        return;
    }
    if(stage==5u){
        if(xfer_cyc==0u)return;
        uint comp_cyc=lget(lstate,SAVED_COMP_CYC);
        uint profitable=(comp_cyc<=xfer_cyc);
        if(lane==0){
            if(profitable){
                lstate[ACTIVE_CODEC]=lget(lstate,SAVED_CODEC);
                lstate[ADAPT_STAGE]=3u;
            }else{
                lstate[ACTIVE_CODEC]=0u;
                lstate[ADAPT_STAGE]=3u;
                lstate[ADAPT_NEXT_PROBE]=lget(lstate,TRANSFERS)+32u;
            }
        }
        lds_fence();
        if(!profitable)adaptive_reclaim_pool(dest_root,lstate,ltags,pm_page,lpool_bmp,base_slots,orig_pool_extents,lane);
        return;
    }
    uint total_sz=0;
    if(lane==0)total_sz=ld(dest_root+HEADERS+win_slot*64u+16u);
    total_sz=scalar(total_sz);
    uint thresh=orig_pool_extents>0u?53248u+64u:47186u+64u;
    if(total_sz<=thresh){
        uint reclaimed_now=lget(lstate,POOL_RECLAIMED);
        if(reclaimed_now!=0u&&scalar(protect_slot)>=base_slots){
            // Defer un-reclaim until the active frame is no longer inside poolBuffer.
            if(lane==0){lstate[ADAPT_STAGE]=0u;lstate[ACTIVE_CODEC]=1u;}
            lds_fence();
            return;
        }
        if(reclaimed_now!=0u){
            if(lane==0){
                for(uint w=0u;w<4u;w++){
                    if(w==win_slot)continue;
                    uint pg_w=lget(lstate,INFLIGHT_PAGE+w);
                    uint sl_w=lget(lstate,INFLIGHT_SLOT+w);
                    if(pg_w!=~0u&&sl_w>=base_slots){
                        wait_slot(dest_root,w,lget(lstate,INFLIGHT_SEQ+w));
                        lstate[INFLIGHT_PAGE+w]=~0u;
                    }
                }
            }
            lds_fence();
            if(lane>=base_slots&&lane<64u){ltags[lane]=~0u;lpf[lane]=0u;lref[lane]=0u;}
            if(lane==0){
                lstate[ACTIVE_SLOTS]=base_slots;
                lstate[EFF_POOL_EXT]=orig_pool_extents;
                lstate[POOL_RECLAIMED]=0u;
                lstate[VICTIM]=0u;
                lstate[VICTIM_LAST]=~0u;
            }
        }
        if(lane==0){
            lstate[SAVED_CODEC]=lget(lstate,ACTIVE_CODEC);
            lstate[ADAPT_STAGE]=4u;
        }
        lds_fence();
    }else{
        uint next_stage=stage+1u;
        if(lane==0){
            lstate[ADAPT_STAGE]=next_stage;
            if(next_stage==1u)lstate[ACTIVE_CODEC]=2u;
            else if(next_stage==2u)lstate[ACTIVE_CODEC]=6u;
            else{
                lstate[ACTIVE_CODEC]=0u;
                lstate[ADAPT_NEXT_PROBE]=lget(lstate,TRANSFERS)+32u;
            }
        }
        lds_fence();
        if(next_stage>=3u)adaptive_reclaim_pool(dest_root,lstate,ltags,pm_page,lpool_bmp,base_slots,orig_pool_extents,lane);
    }
}

INLINE uint enqueue_local_decode(__global uchar *dest_root,__global uchar *frames,__global uchar *pool_base,
    __local uint *lstate,const __local uint *pm_start,__local uint *pm_meta,
    const __local uint *pm_sub01,const __local uint *pm_sub23,
    uint base_slots,uint pool_idx,uint slot,uint page,uint is_demand,uint lane) {
    uint ext_start=lget(pm_start,pool_idx);
    uint meta=lget(pm_meta,pool_idx);
    uint sub01=lget(pm_sub01,pool_idx);
    uint sub23=lget(pm_sub23,pool_idx);
    uint seq=lget(lstate,OCQ_SEQ);
    if(lane==0){
        if(meta<0x10000u)pm_meta[pool_idx]=meta+0x10000u;
        lstate[OCQ_SEQ]=seq+1u;
        lstate[POOL_HITS]=lget(lstate,POOL_HITS)+1u;
        lstate[LOCAL_DECODES]=lget(lstate,LOCAL_DECODES)+1u;
    }
    uint codec_id=scalar(meta&0xffu),sub_mask=scalar((meta>>8)&0xffu);
    uint s0=scalar(sub01&0xffffu),s1=scalar(sub01>>16),s2=scalar(sub23&0xffffu),s3=scalar(sub23>>16);
    uint a0=scalar((s0+15u)&~15u),a1=scalar((s1+15u)&~15u),a2=scalar((s2+15u)&~15u);
    uint b0=scalar(sub_mask&1u),b1=scalar((sub_mask>>1)&1u),b2=scalar((sub_mask>>2)&1u),b3=scalar((sub_mask>>3)&1u);
    uint base_off=scalar(ext_start*4096u);
    uint fl_base=scalar((is_demand?FLAG_HIGH_PRIO:0u)+(FLAG_PROFILE+FLAG_SKIP_CRC+FLAG_LOCAL_DECODE));
    __global uchar *dst_frame=frame_va(frames,pool_base,base_slots,slot);
    uint seq_off=scalar(64u+(seq&15u)*128u);
    if(lane<16u){
        uint w=lane>>2u;
        uint q=lane&3u;
        uint sw=(w==0u)?s0:((w==1u)?s1:((w==2u)?s2:s3));
        uint sub_bit=(w==0u)?b0:((w==1u)?b1:((w==2u)?b2:b3));
        uint off=base_off+((w>=1u)?a0:0u)+((w>=2u)?a1:0u)+((w>=3u)?a2:0u);
        ulong src=(ulong)(pool_base+off);
        ulong dst=(ulong)(dst_frame+w*16384u);
        uint4 v=(uint4)(0u);
        if(q==0u)v=(uint4)(seq*4u+w,2u,(uint)src,(uint)(src>>32));
        else if(q==1u)v=(uint4)((uint)dst,(uint)(dst>>32),0u,0u);
        else if(q==2u)v=(uint4)(codec_id,sw,0u,sub_bit+fl_base);
        else v=(uint4)(0u,0u,1u,0u);
        __global uchar *cmd=dest_root+mul_stride(w)+seq_off;
        store4_async(cmd+q*16u,v);
    }
    drain();
    uint k=scalar(seq&3u);
    if(lane<4u)store_async(dest_root+mul_stride(lane)+4u,seq+1u);
    if(lane==0){
        lstate[OCQ_INFLIGHT_PAGE+k]=page;
        lstate[OCQ_INFLIGHT_SLOT+k]=slot;
        lstate[OCQ_INFLIGHT_SEQ+k]=seq;
    }
    if(is_demand)drain();
    lds_fence();
    return k;
}

// Every lane participates; 32 lanes write one complete descriptor in parallel.
// Templates and source/dest physical page tables are served from LDS (0 remote reads).
INLINE uint enqueue_page(__global uchar *source_root,__global uchar *dest_root,
    const __global uchar *backing,__global uchar *frames,__global uchar *pool_base,
    __local uint *lstate,const __local uint *ltmpl,
    const __local uint *lsrc_pa_lo,const __local uint *lsrc_pa_hi,
    const __local uint *ldst_pa_lo,const __local uint *ldst_pa_hi,
    uint base_slots,uint page,uint slot,uint helpers,
    uint stream_window,uint is_demand,uint flags_mask,uint active_codec,uint lane) {
    uint sequence=scalar(lstate[TRANSFERS]);
    uint win_slot=mod_win(sequence,stream_window);
    uint enc_off=win_slot*65536u;
    uint scr_off=win_slot*256u;
    ulong input=(ulong)backing+(ulong)page*65536u;
    ulong input_pa=(ulong)lget(lsrc_pa_lo,page)|((ulong)lget(lsrc_pa_hi,page)<<32);
    ulong output=(ulong)frame_va(frames,pool_base,base_slots,slot);
    ulong output_pa=(ulong)lget(ldst_pa_lo,slot)|((ulong)lget(ldst_pa_hi,slot)<<32);
    uint fl=(is_demand?FLAG_HIGH_PRIO:0u)+FLAG_PROFILE+(flags_mask&FLAG_SKIP_CRC);
    for(uint w=0;w<4;w++){
        __global uchar *cmd=source_root+mul_stride(w)+64u+(sequence&15u)*128u;
        if(lane<32){
            uint value=ltmpl[w*32u+lane];
            uint partner=shuffle(value,lane^1u);
            ulong src=input+w*16384u,spa=input_pa+w*16384u;
            ulong dst=output+w*16384u,dpa=output_pa+w*16384u;
            if(lane==0)value=sequence*4u+w;
            if(lane==2)value=(uint)src;if(lane==3)value=(uint)(src>>32);
            if(lane==4||lane==18||lane==20||lane==30){
                ulong base64=(((ulong)partner<<32)|(ulong)value)+enc_off;
                value=(uint)base64;
            }
            if(lane==5||lane==19||lane==21||lane==31){
                ulong base64=(((ulong)value<<32)|(ulong)partner)+enc_off;
                value=(uint)(base64>>32);
            }
            if(lane==6){
                ulong base64=(((ulong)partner<<32)|(ulong)value)+scr_off;
                value=(uint)base64;
            }
            if(lane==7){
                ulong base64=(((ulong)value<<32)|(ulong)partner)+scr_off;
                value=(uint)(base64>>32);
            }
            if(lane==8)value=active_codec;
            if(lane==11)value=fl;
            if(lane==16)value=(uint)spa;if(lane==17)value=(uint)(spa>>32);
            if(lane==22)value=(uint)dst;if(lane==23)value=(uint)(dst>>32);
            if(lane==24)value=(uint)dpa;if(lane==25)value=(uint)(dpa>>32);
            if(lane==28)value=(uint)input;if(lane==29)value=(uint)(input>>32);
            store_async(cmd+lane*4u,value);
        }
    }
    drain();
    sequence++;
    if(lane==0)lstate[TRANSFERS]=sequence;
    if(helpers){
        if(lane<4u)store_async(source_root+mul_stride(lane)+4u,sequence);
        drain();
    }
    if(lane==0){
        if(is_demand)st(source_root+DEMAND,sequence);
        else store_async(source_root+DEMAND,sequence);
    }
    lds_fence();
    return sequence;
}

INLINE void retire_inflight(__global uchar *dest_root,__global uchar *dest_encoded,__global uchar *pool_base,
    __local uint *lstate,__local uint *ltags,__local uint *lpf,__local uint *lref,
    __local uint *pm_page,__local uint *pm_start,__local uint *pm_cnt,
    __local uint *pm_meta,__local uint *pm_sub01,__local uint *pm_sub23,__local uint *lpool_bmp,
    uint win_slot,uint base_slots,uint orig_pool_extents,uint helpers,uint adaptive,uint count_late,uint protect_slot,uint lane) {
    uint pg=lget(lstate,INFLIGHT_PAGE+win_slot);
    if(pg!=~0u){
        uint seq=lget(lstate,INFLIGHT_SEQ+win_slot);
        if(lane==0){
            if(scalar(ld(dest_root+SLOT_READY+win_slot*4u))<seq){
                if(count_late)lstate[LATE]=lget(lstate,LATE)+1u;
                wait_slot(dest_root,win_slot,seq);
            }
        }
        if(helpers){
            adaptive_update(dest_root,lstate,ltags,lpf,lref,pm_page,lpool_bmp,win_slot,base_slots,orig_pool_extents,adaptive,protect_slot,0u,seq-1u,lane);
            uint eff_ext=lget(lstate,EFF_POOL_EXT);
            if(eff_ext>0u)pool_try_insert(dest_root,dest_encoded,pool_base,lstate,pm_page,pm_start,pm_cnt,pm_meta,pm_sub01,pm_sub23,lpool_bmp,win_slot,eff_ext,pg,lane);
        }
        if(lane==0)lstate[INFLIGHT_PAGE+win_slot]=~0u;
        lds_fence();
    }
}

INLINE void retire_inflight_pair(__global uchar *dest_root,__global uchar *dest_encoded,__global uchar *pool_base,
    __local uint *lstate,__local uint *ltags,__local uint *lpf,__local uint *lref,
    __local uint *pm_page,__local uint *pm_start,__local uint *pm_cnt,
    __local uint *pm_meta,__local uint *pm_sub01,__local uint *pm_sub23,__local uint *lpool_bmp,
    uint w0,uint w1,uint base_slots,uint orig_pool_extents,uint helpers,uint adaptive,uint late0,uint protect_slot,uint lane) {
    for(uint i=0;i<2u;i++){
        uint w=i==0u?w0:w1;
        uint cl=i==0u?late0:0u;
        if(w!=~0u&&(i==0u||w1!=w0))retire_inflight(dest_root,dest_encoded,pool_base,lstate,ltags,lpf,lref,pm_page,pm_start,pm_cnt,pm_meta,pm_sub01,pm_sub23,lpool_bmp,w,base_slots,orig_pool_extents,helpers,adaptive,cl,protect_slot,lane);
    }
}

__attribute__((reqd_work_group_size(64,1,1)))
__kernel void paged_consumer(__global uchar *source_root,__global uchar *dest_root,
    const __global uchar *backing,__global uchar *frames,__global uint *results,
    __global uchar *profile,
    uint accesses,uint slots,uint rounds,uint config,uint pages,uint pool_extents) {
    __local uint lstate[68];
    __local uint ltags[64];
    __local uint lpf[64];
    __local uint lref[64];
    __local uint pm_page[64];
    __local uint pm_start[64];
    __local uint pm_cnt[64];
    __local uint pm_meta[64];
    __local uint pm_sub01[64];
    __local uint pm_sub23[64];
    __local uint lpool_bmp[128];
    __local uint ltrace[256];
    __local uint lsrc_pa_lo[256];
    __local uint lsrc_pa_hi[256];
    __local uint ldst_pa_lo[64];
    __local uint ldst_pa_hi[64];
    __local uint ltmpl[128];

    uint lane=__builtin_amdgcn_workitem_id_x()&63u;
    uint cfg=scalar(config);
    uint helpers=scalar(cfg&1u);
    uint prefetch=scalar((cfg>>1)&1u);
    uint stream_window=scalar((cfg>>2)&7u);
    uint flags_mask=scalar((cfg>>5)&15u);
    uint initial_codec=scalar((cfg>>9)&15u);
    uint adaptive=scalar((cfg>>13)&1u);
    if(stream_window==0u)stream_window=1u;
    stream_window=scalar(stream_window);
    accesses=scalar(accesses);slots=scalar(slots);rounds=scalar(rounds);pages=scalar(pages);pool_extents=scalar(pool_extents);
    __global uchar *dest_encoded=(__global uchar *)ld64(dest_root+0xe020u);
    __global uchar *pool_base=(__global uchar *)ld64(dest_root+0xe028u);

    // Parallel initialization & LDS preload of trace, templates, and physical page tables.
    lstate[lane]=0u;
    ltags[lane]=~0u;
    lpf[lane]=0u;
    lref[lane]=0u;
    pm_page[lane]=~0u;
    lpool_bmp[lane]=0u;
    lpool_bmp[lane+64u]=0u;
    for(uint i=lane;i<accesses;i+=64u)ltrace[i]=ready(load_async(dest_root+TRACE+i*4u));
    for(uint i=lane;i<pages;i+=64u){
        uint lo=load_async(source_root+PHYSICAL_PAGES+i*8u);
        uint hi=load_async(source_root+PHYSICAL_PAGES+i*8u+4u);
        lo=ready(lo);__asm volatile("":"+v"(hi):"v"(lo));
        lsrc_pa_lo[i]=lo;lsrc_pa_hi[i]=hi;
    }
    uint max_slots=scalar(slots+(pool_extents>>4u));
    if(max_slots>64u)max_slots=64u;
    if(lane<max_slots){
        uint lo=load_async(dest_root+PHYSICAL_PAGES+lane*8u);
        uint hi=load_async(dest_root+PHYSICAL_PAGES+lane*8u+4u);
        lo=ready(lo);__asm volatile("":"+v"(hi):"v"(lo));
        ldst_pa_lo[lane]=lo;ldst_pa_hi[lane]=hi;
    }
    for(uint i=lane;i<128u;i+=64u)ltmpl[i]=ready(load_async(dest_root+TEMPLATES+i*4u));
    if(lane==0){
        lstate[PREVIOUS]=~0u;
        lstate[PREVIOUS2]=~0u;
        lstate[ACTIVE_CODEC]=initial_codec;
        lstate[PF_DEGREE]=stream_window>1u?(stream_window<2u?stream_window:2u):1u;
        lstate[ACTIVE_SLOTS]=slots;
        lstate[EFF_POOL_EXT]=pool_extents;
        lstate[POOL_RECLAIMED]=0u;
        lstate[POOL_LAST_ENT]=~0u;
        lstate[VICTIM_LAST]=~0u;
        for(uint w=0;w<4u;w++){
            lstate[INFLIGHT_PAGE+w]=~0u;
            lstate[OCQ_INFLIGHT_PAGE+w]=~0u;
        }
    }
    lds_fence();

    for(uint access=0;access<accesses;access++){
        uint page=scalar(ltrace[access]);
        uint cur_slots=scalar(lstate[ACTIVE_SLOTS]);
        uint eff_ext=scalar(lstate[EFF_POOL_EXT]);
        uint slot=0,action=0,pool_idx=~0u,wait_w=~0u,retire_w=~0u,ocq_wait=~0u,ocq_retire=~0u;
        __global uchar *record=profile+access*32u;
        if(lane==0)stamp(record,clock_cycles());
        slot=lookup(ltags,cur_slots,page,lane);
        if(slot==~0u&&eff_ext>0u)pool_idx=pool_lookup(pm_page,page,lane);
        uint is_hit=(slot!=~0u);
        if(is_hit){
            wait_w=find_inflight_page(lstate,stream_window,page,lane);
            ocq_wait=find_ocq_page(lstate,page,lane);
            if(lane==0){
                lstate[HITS]=lget(lstate,HITS)+1u;
                if(lget(lpf,slot)){
                    lstate[USEFUL]=lget(lstate,USEFUL)+1u;lpf[slot]=0u;
                }else{
                    // True reuse hit sets ref=1 (first consumption of a prefetch does not).
                    lref[slot]=1u;
                }
            }
        }else{
            slot=victim_wave(lstate,ltags,lref,cur_slots,~0u,stream_window,lane);
            wait_w=find_inflight_slot(lstate,stream_window,slot,~0u,lane);
            ocq_wait=find_ocq_slot(lstate,slot,lane);
            if(lane==0){
                lstate[MISSES]=lget(lstate,MISSES)+1u;
                if(eff_ext>0u&&pool_idx!=~0u){
                    uint next_ocq_k=lget(lstate,OCQ_SEQ)&3u;
                    if(lget(lstate,OCQ_INFLIGHT_PAGE+next_ocq_k)!=~0u)ocq_retire=next_ocq_k;
                    assign_frame(lstate,ltags,lpf,lref,slot,page,0u);
                    action=2u;
                }else{
                    if(eff_ext>0u)lstate[POOL_MISSES]=lget(lstate,POOL_MISSES)+1u;
                    uint next_seq=lget(lstate,TRANSFERS)+1u;
                    uint win_slot=mod_win(next_seq-1u,stream_window);
                    if(lget(lstate,INFLIGHT_PAGE+win_slot)!=~0u)retire_w=win_slot;
                    assign_frame(lstate,ltags,lpf,lref,slot,page,0u);
                    action=1u;
                }
            }
        }
        lds_fence();
        slot=scalar(slot);action=scalar(action);pool_idx=scalar(pool_idx);is_hit=scalar(is_hit);
        wait_w=scalar(wait_w);retire_w=scalar(retire_w);ocq_wait=scalar(ocq_wait);ocq_retire=scalar(ocq_retire);
        if(wait_w!=~0u||retire_w!=~0u)retire_inflight_pair(dest_root,dest_encoded,pool_base,lstate,ltags,lpf,lref,pm_page,pm_start,pm_cnt,pm_meta,pm_sub01,pm_sub23,lpool_bmp,wait_w,retire_w,slots,pool_extents,helpers,adaptive,is_hit,slot,lane);
        if(ocq_wait!=~0u||ocq_retire!=~0u)wait_local_decode_pair(dest_root,lstate,ocq_wait,ocq_retire,is_hit,lane);
        if(action==2u){
            uint ocq_k=enqueue_local_decode(dest_root,frames,pool_base,lstate,pm_start,pm_meta,pm_sub01,pm_sub23,slots,pool_idx,slot,page,1u,lane);
            wait_local_decode(dest_root,lstate,ocq_k,0u,lane);
        }else if(action==1u){
            uint active_codec=scalar(lstate[ACTIVE_CODEC]);
            ulong miss_t0=0ul;
            if(lane==0u)miss_t0=clock_cycles();
            uint sequence=enqueue_page(source_root,dest_root,backing,frames,pool_base,lstate,ltmpl,lsrc_pa_lo,lsrc_pa_hi,ldst_pa_lo,ldst_pa_hi,slots,page,slot,helpers,stream_window,1u,flags_mask,active_codec,lane);
            uint win_slot=mod_win(sequence-1u,stream_window);
            if(lane==0)wait_slot(dest_root,win_slot,sequence);
            if(helpers){
                uint eff_before=scalar(lstate[EFF_POOL_EXT]);
                if(eff_before>0u&&active_codec!=0u)pool_try_insert(dest_root,dest_encoded,pool_base,lstate,pm_page,pm_start,pm_cnt,pm_meta,pm_sub01,pm_sub23,lpool_bmp,win_slot,eff_before,page,lane);
                uint xfer_cyc=0u;
                if(lane==0u)xfer_cyc=(uint)(clock_cycles()-miss_t0);
                xfer_cyc=scalar(xfer_cyc);
                if(xfer_cyc==0u)xfer_cyc=1u;
                adaptive_update(dest_root,lstate,ltags,lpf,lref,pm_page,lpool_bmp,win_slot,slots,pool_extents,adaptive,slot,xfer_cyc,sequence-1u,lane);
            }
        }
        if(lane==0)stamp(record+8u,clock_cycles());

        // Track stride confidence for both demand and prefetch so Raw-Demand,
        // Raw-Prefetch, and CompFetch-SW share identical Bimodal CLOCK scan detection.
        int stride_delta=0;
        if(lane==0)stride_delta=stride_update(lstate,page);
        lds_fence();
        stride_delta=(int)scalar((uint)stride_delta);

        if(prefetch){
            int delta=stride_delta;uint deg=0;
            cur_slots=scalar(lstate[ACTIVE_SLOTS]);
            if(lane==0){
                if(access>0&&(access&7u)==0u){
                    uint d_use=lget(lstate,USEFUL)-lget(lstate,PF_LAST_USEFUL);
                    uint d_unu=lget(lstate,UNUSED)-lget(lstate,PF_LAST_UNUSED);
                    uint d_lat=lget(lstate,LATE)-lget(lstate,PF_LAST_LATE);
                    uint d_iss=lget(lstate,ISSUED)-lget(lstate,PF_LAST_ISSUED);
                    uint cong=scalar(ld(dest_root+CONGESTION))&0xffu;
                    uint cur_d=lget(lstate,PF_DEGREE);
                    if(d_iss>0u){
                        if(d_unu*4u>d_iss||cong>=16u)cur_d=cur_d>0u?cur_d-1u:0u;
                        else if(d_use*4u>=d_iss*3u&&d_lat>0u&&cong<16u)cur_d=(cur_d+1u<stream_window)?(cur_d+1u):stream_window;
                    }
                    lstate[PF_DEGREE]=cur_d;
                    lstate[PF_LAST_USEFUL]=lget(lstate,USEFUL);
                    lstate[PF_LAST_UNUSED]=lget(lstate,UNUSED);
                    lstate[PF_LAST_LATE]=lget(lstate,LATE);
                    lstate[PF_LAST_ISSUED]=lget(lstate,ISSUED);
                }
                deg=lget(lstate,PF_DEGREE);
                if(deg>=cur_slots)deg=cur_slots-1u;
            }
            lds_fence();
            delta=(int)scalar((uint)delta);deg=scalar(deg);
            if(delta!=0&&deg>0u&&access+1u<accesses){
                for(uint k=1u;k<=deg;k++){
                    int next_pg=(int)page+(int)k*delta;
                    if(next_pg<0||next_pg>=(int)pages)break;
                    cur_slots=lget(lstate,ACTIVE_SLOTS);
                    eff_ext=lget(lstate,EFF_POOL_EXT);
                    uint pf_hit=lookup(ltags,cur_slots,(uint)next_pg,lane);
                    if(pf_hit!=~0u)continue;
                    uint pf_action=0,pf_slot=0,pf_pool=~0u,pf_wait=~0u,pf_retire=~0u,pf_ocq_wait=~0u,pf_ocq_retire=~0u;
                    if(eff_ext>0u)pf_pool=pool_lookup(pm_page,(uint)next_pg,lane);
                    pf_slot=victim_wave(lstate,ltags,lref,cur_slots,slot,stream_window,lane);
                    if(pf_pool!=~0u){
                        pf_wait=find_inflight_slot(lstate,stream_window,pf_slot,~0u,lane);
                        pf_ocq_wait=find_ocq_slot(lstate,pf_slot,lane);
                        if(lane==0){
                            uint next_ocq_k=lget(lstate,OCQ_SEQ)&3u;
                            if(lget(lstate,OCQ_INFLIGHT_PAGE+next_ocq_k)!=~0u)pf_ocq_retire=next_ocq_k;
                            assign_frame(lstate,ltags,lpf,lref,pf_slot,(uint)next_pg,1u);
                            lstate[ISSUED]=lget(lstate,ISSUED)+1u;
                            pf_action=2u;
                        }
                    }else{
                        if(lane==0){
                            uint next_seq=lget(lstate,TRANSFERS)+1u;
                            uint win_slot=mod_win(next_seq-1u,stream_window);
                            if(lget(lstate,INFLIGHT_PAGE+win_slot)!=~0u)pf_retire=win_slot;
                        }
                        pf_retire=scalar(pf_retire);
                        pf_wait=find_inflight_slot(lstate,stream_window,pf_slot,pf_retire,lane);
                        pf_ocq_wait=find_ocq_slot(lstate,pf_slot,lane);
                        if(lane==0){
                            assign_frame(lstate,ltags,lpf,lref,pf_slot,(uint)next_pg,1u);
                            lstate[ISSUED]=lget(lstate,ISSUED)+1u;
                            pf_action=1u;
                        }
                    }
                    lds_fence();
                    pf_action=scalar(pf_action);pf_slot=scalar(pf_slot);pf_pool=scalar(pf_pool);
                    pf_wait=scalar(pf_wait);pf_retire=scalar(pf_retire);pf_ocq_wait=scalar(pf_ocq_wait);pf_ocq_retire=scalar(pf_ocq_retire);
                    uint pf_guard=scalar(slot>=slots?slot:pf_slot);
                    if(pf_wait!=~0u||pf_retire!=~0u)retire_inflight_pair(dest_root,dest_encoded,pool_base,lstate,ltags,lpf,lref,pm_page,pm_start,pm_cnt,pm_meta,pm_sub01,pm_sub23,lpool_bmp,pf_wait,pf_retire,slots,pool_extents,helpers,adaptive,0u,pf_guard,lane);
                    if(pf_ocq_wait!=~0u||pf_ocq_retire!=~0u)wait_local_decode_pair(dest_root,lstate,pf_ocq_wait,pf_ocq_retire,0u,lane);
                    if(pf_action==2u){
                        enqueue_local_decode(dest_root,frames,pool_base,lstate,pm_start,pm_meta,pm_sub01,pm_sub23,slots,pf_pool,pf_slot,(uint)next_pg,0u,lane);
                    }else if(pf_action==1u){
                        uint active_codec=scalar(lstate[ACTIVE_CODEC]);
                        uint sequence=enqueue_page(source_root,dest_root,backing,frames,pool_base,lstate,ltmpl,lsrc_pa_lo,lsrc_pa_hi,ldst_pa_lo,ldst_pa_hi,slots,(uint)next_pg,pf_slot,helpers,stream_window,0u,flags_mask,active_codec,lane);
                        uint win_slot=mod_win(sequence-1u,stream_window);
                        if(lane==0){
                            lstate[INFLIGHT_PAGE+win_slot]=(uint)next_pg;
                            lstate[INFLIGHT_SLOT+win_slot]=pf_slot;
                            lstate[INFLIGHT_SEQ+win_slot]=sequence;
                        }
                        lds_fence();
                    }
                }
            }
        }
        if(lane==0)stamp(record+16u,clock_cycles());
        __global uchar *fptr=frame_va(frames,pool_base,slots,slot);
        uint acc=lane+1u;
        for(uint step=0;step<256u;step+=16u){
            uint x0=load_async(fptr+(step+0u)*256u+lane*4u);
            uint x1=load_async(fptr+(step+1u)*256u+lane*4u);
            uint x2=load_async(fptr+(step+2u)*256u+lane*4u);
            uint x3=load_async(fptr+(step+3u)*256u+lane*4u);
            uint x4=load_async(fptr+(step+4u)*256u+lane*4u);
            uint x5=load_async(fptr+(step+5u)*256u+lane*4u);
            uint x6=load_async(fptr+(step+6u)*256u+lane*4u);
            uint x7=load_async(fptr+(step+7u)*256u+lane*4u);
            uint x8=load_async(fptr+(step+8u)*256u+lane*4u);
            uint x9=load_async(fptr+(step+9u)*256u+lane*4u);
            uint xa=load_async(fptr+(step+10u)*256u+lane*4u);
            uint xb=load_async(fptr+(step+11u)*256u+lane*4u);
            uint xc=load_async(fptr+(step+12u)*256u+lane*4u);
            uint xd=load_async(fptr+(step+13u)*256u+lane*4u);
            uint xe=load_async(fptr+(step+14u)*256u+lane*4u);
            uint xf=load_async(fptr+(step+15u)*256u+lane*4u);
            x0=ready(x0);
            __asm volatile("":"+v"(x1),"+v"(x2),"+v"(x3),"+v"(x4),"+v"(x5),"+v"(x6),"+v"(x7),"+v"(x8),"+v"(x9),"+v"(xa),"+v"(xb),"+v"(xc),"+v"(xd),"+v"(xe),"+v"(xf):"v"(x0));
            acc=((acc<<5)|(acc>>27))+x0;
            acc=((acc<<5)|(acc>>27))+x1;
            acc=((acc<<5)|(acc>>27))+x2;
            acc=((acc<<5)|(acc>>27))+x3;
            acc=((acc<<5)|(acc>>27))+x4;
            acc=((acc<<5)|(acc>>27))+x5;
            acc=((acc<<5)|(acc>>27))+x6;
            acc=((acc<<5)|(acc>>27))+x7;
            acc=((acc<<5)|(acc>>27))+x8;
            acc=((acc<<5)|(acc>>27))+x9;
            acc=((acc<<5)|(acc>>27))+xa;
            acc=((acc<<5)|(acc>>27))+xb;
            acc=((acc<<5)|(acc>>27))+xc;
            acc=((acc<<5)|(acc>>27))+xd;
            acc=((acc<<5)|(acc>>27))+xe;
            acc=((acc<<5)|(acc>>27))+xf;
        }
        for(uint r=0;r<rounds;r++)acc=((acc<<5)|(acc>>27))*1664525u+1013904223u;
        store_async((__global uchar *)(results+access*64u+lane),acc);
        if(lane==0)stamp(record+24u,clock_cycles());
    }
    for(uint w=0;w<stream_window;w++){
        retire_inflight(dest_root,dest_encoded,pool_base,lstate,ltags,lpf,lref,pm_page,pm_start,pm_cnt,pm_meta,pm_sub01,pm_sub23,lpool_bmp,w,slots,pool_extents,helpers,adaptive,0u,slots,lane);
    }
    for(uint k=0;k<4u;k++){
        wait_local_decode(dest_root,lstate,k,0u,lane);
    }
    uint final_slots=scalar(lstate[ACTIVE_SLOTS]);
    if(lane==0){
        wait_page(dest_root,lget(lstate,TRANSFERS));
        for(uint i=0;i<final_slots;i++)if(lget(lpf,i))lstate[UNUSED]=lget(lstate,UNUSED)+1u;
    }
    lds_fence();
    // Flush final telemetry counters & resident frame tags back to dest_root for host verification.
    if(lane<20u)store_async(dest_root+STATE+lane*4u,lstate[lane]);
    if(lane<max_slots)store_async(dest_root+TAGS+lane*4u,lane<final_slots?ltags[lane]:~0u);
    drain();
    if(lane==0)st(source_root+DEMAND,lget(lstate,TRANSFERS)|0x80000000u);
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
