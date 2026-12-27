// Independent integer reference for noise.IntN(seed, 100, id).
// Matches the unsigned 64-bit arithmetic in the cited source revision.
const mask = (1n << 64n) - 1n;
function rot(x, k) {
  return ((x << k) | (x >> (64n - k))) & mask;
}
function hash(id, seed) {
  let x = id ^ (((0x1cad21f72c81017cn ^ 0xdb979083e96dd4den) + BigInt(seed)) & mask);
  x ^= rot(x, 49n) ^ rot(x, 24n);
  x = (x * 0x9fb21c651e98df25n) & mask;
  x ^= (x >> 35n) + 4n;
  x = (x * 0x9fb21c651e98df25n) & mask;
  return x ^ (x >> 28n);
}
function bucket(seed, id) {
  return Number(hash(BigInt(id), seed) % 100n);
}
let initial = 0, expanded = 0, reseeded = 0, kept = 0, keptReseeded = 0;
for (let id = 0; id < 10000; id++) {
  const old = bucket(42, id) < 10;
  const next = bucket(42, id) < 20;
  const other = bucket(43, id) < 20;
  if (old) initial++;
  if (next) expanded++;
  if (other) reseeded++;
  if (old && next) kept++;
  if (old && other) keptReseeded++;
  if (bucket(43, id) !== bucket(42, id ^ 1)) {
    throw Error("seed pairs no longer match");
  }
}
const got = [initial, expanded, reseeded, kept, keptReseeded];
if (String(got) !== String([1022, 1996, 1996, 1022, 215])) {
  throw Error(`unexpected counts: ${got}`);
}
console.log("10%, seed 42:", initial);
console.log(`20%, seed 42: ${expanded} total, ${kept} kept`);
console.log(`20%, seed 43: ${reseeded} total, ${keptReseeded} kept`);
for (let id = 0; id < 4; id++) {
  console.log(id, bucket(42, id), bucket(43, id));
}
