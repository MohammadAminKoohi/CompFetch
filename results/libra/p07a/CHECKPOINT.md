# P7A validated design checkpoint

Predecessor P7:8e7e05ee3430498c5b1f97a113a9938eecbede60, branch LIBRA.
P7A is a design/diagnostic gate only; historical P3 remains PARTIAL.
The process-identity diagnostic still demonstrates the existing allocator defect.
Three opt-in future tests intentionally fail; none is an implemented capability.

Before P7B0 code, reran:
  python3 scripts/libra-phase7a.py --out results/libra/p07b0/p7a-checkpoint-validation
All16 expected exits matched:13 ordinary successful commands and3 specified future
failures. Both full readonly uncached Go suites and FIR2/4 pass.1087 module hashes
and all10 P7A file hashes match the previous design audit inventory.

Checkpoint includes only10 known source/test/script/docs files and this README.
Large raw evidence/archives/binaries/user files are excluded. Exact SHA is recorded
postcommit under results/libra/p07b0/p7a-checkpoint.json; no P7B code in this commit.
