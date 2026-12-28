// Reference calculation of Sparse2 at the source revision in reproduce.txt.
// This implementation mirrors the occupancy rule and rounds float32 operations.
const mask = (1n << 64n) - 1n;
const f32 = Math.fround;
const rot = (v, k) => ((v << k) | (v >> (64n - k))) & mask;
function hash(v, seed) {
  let x = ((v ^ (0x1cad21f72c81017cn ^ 0xdb979083e96dd4den)) + seed) & mask;
  x ^= rot(x, 49n) ^ rot(x, 24n);
  x = (x * 0x9fb21c651e98df25n) & mask;
  x ^= (x >> 35n) + 4n;
  x = (x * 0x9fb21c651e98df25n) & mask;
  return x ^ (x >> 28n);
}
const random = (seed, key) => f32(f32(Number(hash(key, BigInt(seed)) >> 32n)) / 2**32);
const intN = (seed, n, key) => Number(hash(BigInt(key), BigInt(seed)) % BigInt(n));

function sparse2(seed, width, height, gap) {
  const r1 = Math.ceil(width / (2 * gap));
  const r2 = Math.ceil(height / (2 * gap));
  const w = r1 * 4 + 10, h = r2 * 4 + 10;
  const grid = new Set();
  const output = [];
  function tryCell(ix, iy) {
    for (let t = 0; t < 2; t++) {
      const key = ((BigInt(ix) * 0x9e3779b97f4a7c15n) ^
                   (BigInt(iy) * 0xc2b2ae3d27d4eb4fn)) & mask;
      const z = hash(key, BigInt(seed ^ t));
      const x = f32(ix + f32(random(seed, z) - 0.5));
      const y = f32(iy + f32(random(seed ^ 1, z) - 0.5));
      const gx = Math.trunc(x / 0.5) + w / 2;
      const gy = Math.trunc(y / 0.5) + h / 2;
      if (gx < 0 || gy < 0 || gx >= w || gy >= h) continue;
      let valid = true;
      for (let dy = -2; dy <= 2; dy++) {
        for (let dx = -2; dx <= 2; dx++) {
          const nx = gx + dx, ny = gy + dy;
          if (nx >= 0 && nx < w && ny >= 0 && ny < h && grid.has(ny * w + nx)) valid = false;
        }
      }
      if (!valid) continue;
      grid.add(gy * w + gx);
      const px = Math.trunc(f32(f32(x * gap) + width / 2));
      const py = Math.trunc(f32(f32(y * gap) + height / 2));
      if (px >= 0 && py >= 0 && px < width && py < height) output.push([px, py]);
      return;
    }
  }
  tryCell(0, 0);
  for (let r = 1; r <= Math.max(r1, r2); r++) {
    if (r <= r2) for (const y of [-r, r])
      for (let x = Math.max(-r, -r1); x <= Math.min(r, r1); x++) tryCell(x, y);
    if (r <= r1) for (const x of [-r, r])
      for (let y = Math.max(-r + 1, -r2); y <= Math.min(r - 1, r2); y++) tryCell(x, y);
  }
  return output;
}
function stats(points, gap) {
  let closest = Infinity, closePairs = 0;
  for (let i = 0; i < points.length; i++) {
    for (let j = 0; j < i; j++) {
      const dx = points[i][0] - points[j][0], dy = points[i][1] - points[j][1];
      const squared = dx*dx + dy*dy;
      closest = Math.min(closest, squared);
      if (squared < gap*gap) closePairs++;
    }
  }
  return {count: points.length, minDistanceSquared: closest, closePairs};
}
const w = 192, h = 128, gap = 8, seed = 42;
const sparse = sparse2(seed, w, h, gap);
const randomPoints = sparse.map((_, i) => [intN(seed, w, 2*i), intN(seed, h, 2*i+1)]);
const data = {w, h, gap, seed, sparse, randomPoints, sparseStats: stats(sparse, gap), randomStats: stats(randomPoints, gap)};
console.log(JSON.stringify(data));
