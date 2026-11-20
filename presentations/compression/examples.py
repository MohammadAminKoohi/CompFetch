"""Run the tutorial's reduced-size, lossless examples (not production formats)."""
import math
import struct

def check_examples():
    counts = {'A': 8, 'B': 4, 'C': 2, 'D': 2}
    codes = {'A':'0', 'B':'10', 'C':'110', 'D':'111'}
    entropy = -sum((n/16)*math.log2(n/16) for n in counts.values())
    assert entropy == 1.75 and sum(counts[s]*len(codes[s]) for s in counts)==28
    bits = '010110111'; decoded=''; prefix=''
    reverse={v:k for k,v in codes.items()}
    for bit in bits:
        prefix+=bit
        if prefix in reverse:
            decoded+=reverse[prefix];prefix=''
    assert decoded=='ABCD' and not prefix
    print('Entropy: 1.75 bits/symbol; Huffman: 28 payload bits; 010110111 -> ABCD')
    words=[0,7,0,0,9,0,2,0]
    mask=sum((v!=0)<<i for i,v in enumerate(words))
    packed=[v for v in words if v]
    restored=[packed[(mask&((1<<i)-1)).bit_count()] if (mask>>i)&1 else 0 for i in range(8)]
    assert mask==0x52 and packed==[7,9,2] and restored==words
    print('Zero-Mask: mask 0x52; packed [7,9,2]; ranks restore all positions')
    words=[0,1000,1003,998,0,1001];base=1000
    mask=sum((v!=0)<<i for i,v in enumerate(words))
    deltas=bytes((v-base)&255 for v in words if v)
    assert mask==0x2e and deltas==bytes([0,3,254,1])
    signed=[struct.unpack('b',bytes([v]))[0] for v in deltas]
    restored=[base+signed[(mask&((1<<i)-1)).bit_count()] if (mask>>i)&1 else 0 for i in range(6)]
    assert restored==words
    print('BDI: base 1000, mask 0x2E, bytes 00 03 FE 01; signed reconstruction exact')
    values=[128,129,130,131,128,129,130,131]
    planes=[sum(((v>>b)&1)<<i for i,v in enumerate(values)) for b in range(8)]
    q=planes[:]
    for b in range(1,7):q[b]=planes[b]^planes[b+1]
    recovered=q[:]
    for b in range(6,0,-1):recovered[b]^=recovered[b+1]
    restored=[sum(((recovered[b]>>i)&1)<<b for b in range(8)) for i in range(8)]
    assert restored==values
    a=struct.unpack('<I',struct.pack('<f',0.012345))[0]
    opposite=a^0x80000000
    assert a^opposite==0x80000000 and ((a^opposite)<<1)&0xffffffff==0
    rot=((a<<1)|(a>>31))&0xffffffff
    assert ((rot>>1)|(rot<<31))&0xffffffff==a
    print('Bit planes + XOR invert exactly; FP32 sign-only XOR is removed by the left shift')
    out=bytearray(b'ABC')
    for _ in range(6):out.append(out[-3])
    out+=b'X'
    assert out==b'ABCABCABCX'
    print('LZ77: literal ABC + (distance 3, length 6) + literal X -> ABCABCABCX')
    assert 8+4*62==256 and 4+4*31==128
    assert 8+12+8+16+20==64
    assert math.isclose(2/4+228/512+56/1024,1)
    print('Format sizes, break-even points, and bounded Huffman Kraft sum verified')

if __name__=='__main__':check_examples()
