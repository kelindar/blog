// Reproduce the modeled distribution with Node.js 18+:
// node model.js
// Source: kelindar/approx count.go at 667224bf7a07b62af55e43be95d8b21bcc976e3c.
// Assumes independent uniform draws. This is a numerical model, not a timing benchmark.

function distribution(scale, cap, checkpoints) {
  const end = checkpoints.at(-1);
  const limit = Math.min(cap, end);
  const estimate = c => scale * (Math.pow(1 + 1 / scale, c) - 1);
  const value = Array.from({length:limit+1}, (_,c)=>c===1?1:Math.floor(estimate(c)));
  // Go uses a float32 probability and a random integer from 0 to 2^24-1.
  const rolls = 2 ** 24;
  const p = Array.from({length:limit+1},(_,c)=>c===cap?0:
    Math.min(1, Math.ceil(Math.fround(1/(estimate(c+1)-estimate(c)))*rolls)/rolls));
  let current = new Float64Array(limit+1);
  let next = new Float64Array(limit+1);
  current[0] = 1;

  for (let n=1;n<=end;n++) {
    next[0] = current[0] * (1-p[0]);
    for(let c=1;c<=Math.min(n,limit);c++) {
      next[c] = current[c]*(1-p[c]) + current[c-1]*p[c-1];
    }
    [current,next] = [next,current];

    if (!checkpoints.includes(n)) continue;
    let cumulative=0, error=0, lo, hi;
    for(let c=0;c<=Math.min(n,limit);c++) {
      cumulative += current[c];
      error += current[c] * Math.abs(value[c]-n)/n;
      if (lo===undefined && cumulative>=0.05) lo=value[c];
      if (hi===undefined && cumulative>=0.95) hi=value[c];
    }
    console.log(JSON.stringify({scale, n, lo, hi,
      meanAbsolutePercentError: (error*100).toFixed(2),
      probabilityAtCap: cap<=limit?current[cap]:0,
      maxEstimate:Math.floor(estimate(cap))}));
  }
}

distribution(31, 255, [10_000, 100_000]);
distribution(5250, 65535, [10_000]);
