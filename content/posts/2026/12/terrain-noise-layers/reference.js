// Independent reference for the 2D noise and FBM operations in the pinned
// noise source and Go 1.27 PCG initialization. Float32 arithmetic is rounded.
const f = Math.fround, mask64 = (1n << 64n) - 1n;
const plus = (a,b)=>f(a+b), minus=(a,b)=>f(a-b), times=(a,b)=>f(a*b);
function permutations(seed) {
  let state = BigInt(seed) << 64n;
  const mul = (2549297995355413924n << 64n) | 4865540595714422341n;
  const inc = (6364136223846793005n << 64n) | 1442695040888963407n;
  const mask128=(1n<<128n)-1n;
  function next() {
    state = (state*mul+inc)&mask128;
    let hi=state>>64n, lo=state&mask64;
    hi ^= hi>>32n;
    hi=(hi*0xda942042e4dd58b5n)&mask64;
    hi ^= hi>>48n;
    return (hi*(lo|1n))&mask64;
  }
  function uniform(n) {
    n=BigInt(n);
    if ((n&(n-1n))===0n) return Number(next()&(n-1n));
    let product=next()*n;
    const threshold=(1n<<64n)%n;
    while ((product&mask64)<threshold) product=next()*n;
    return Number(product>>64n);
  }
  const p=Array.from({length:256},(_,i)=>i);
  for(let i=255;i>0;i--){const j=uniform(i+1); [p[i],p[j]]=[p[j],p[i]];}
  return p.concat(p);
}
const base=[[1,1],[-1,1],[1,-1],[-1,-1],[1,0],[-1,0],[1,0],[-1,0],[0,1],[0,-1],[0,1],[0,-1]];
function simplex(seed) {
  const p=permutations(seed), grads=p.map(v=>base[v%12]);
  const f2=f(.36602542), g2=f(.21132487), g=f(2*.21132487-1);
  function corner(x,y,grad) {
    let t=minus(minus(.5,times(x,x)),times(y,y));
    if (t<=0) return 0;
    t=times(t,t);
    const dot=plus(times(grad[0],x),times(grad[1],y));
    return times(times(t,t),dot);
  }
  return (x,y)=>{
    const sk=times(plus(x,y),f2), i=Math.floor(plus(x,sk)), j=Math.floor(plus(y,sk));
    const t=times(f(i+j),g2);
    const x0=minus(x,minus(f(i),t)), y0=minus(y,minus(f(j),t));
    const i1=x0>y0?1:0, j1=1-i1;
    const x1=plus(minus(x0,i1),g2), y1=plus(minus(y0,j1),g2);
    const x2=plus(x0,g), y2=plus(y0,g);
    const ii=i&255, jj=j&255;
    const g0=grads[ii+p[jj]], gm=grads[ii+i1+p[jj+j1]], gf=grads[ii+1+p[jj+1]];
    return times(70,plus(plus(corner(x0,y0,g0),corner(x1,y1,gm)),corner(x2,y2,gf)));
  };
}
function fbm(noise,x,y,gain,octaves) {
  let total=0,sum=0,amp=1,freq=1;
  for(let i=0;i<octaves;i++) {
    sum=plus(sum,times(amp,noise(times(x,freq),times(y,freq))));
    total=plus(total,amp);
    amp=times(amp,gain);
    freq=times(freq,2);
  }
  return f(sum/total);
}
const seed=42,width=64,height=40,scale=16;
const s=simplex(seed),configs=[{octaves:1,gain:.5},{octaves:4,gain:.5},{octaves:4,gain:.8}];
const fields=configs.map(({octaves,gain})=>{
  const pixels=[];
  for(let y=0;y<height;y++)for(let x=0;x<width;x++) {
    const sample=fbm(s,f(x/scale),f(y/scale),f(gain),octaves);
    const v=Math.max(0,Math.min(1,f(plus(sample,1)/2)));
    pixels.push(Math.trunc(times(v,255)));
  }
  let horizontalDeltaSum=0;
  for(let y=0;y<height;y++)for(let x=1;x<width;x++) horizontalDeltaSum+=Math.abs(pixels[y*width+x]-pixels[y*width+x-1]);
  return {octaves,gain,pixels,horizontalDeltaSum};
});
console.log(JSON.stringify({seed,width,height,scale,fields}));
