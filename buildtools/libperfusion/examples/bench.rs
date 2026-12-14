//! Times libperfusion itself, with no Go involved, on the inputs dumped by
//! `TestDumpInputs` of the bench module: what the Go builds could reach at
//! best. Prints its results the way `go test -bench` does, for benchstat.
//!
//! Usage: `cargo run --release --example bench -- <inputs dir> [count] [procs]`,
//! where `procs` is the GOMAXPROCS suffix that the Go benchmark names carry.

use std::hint::black_box;
use std::time::{Duration, Instant};
use std::{env, fs};

/// How long a benchmark runs: `go test`'s default `-benchtime`.
const BUDGET: Duration = Duration::from_secs(1);

fn load(path: &std::path::Path) -> Vec<Vec<u8>> {
    let raw = fs::read(path).expect("readable inputs file");
    let mut inputs = Vec::new();
    let mut at = 0;
    while at < raw.len() {
        let len = u32::from_le_bytes(raw[at..at + 4].try_into().unwrap()) as usize;
        inputs.push(raw[at + 4..at + 4 + len].to_vec());
        at += 4 + len;
    }
    inputs
}

/// Calls `check` on the inputs in turn, one per iteration as the Go benchmark
/// does, and returns the iterations run and the mean time of one, in
/// nanoseconds.
fn time(inputs: &[Vec<u8>], check: impl Fn(&[u8]) -> bool) -> (u64, f64) {
    let mut next = 0;
    let mut round = |iterations: u64| {
        let start = Instant::now();
        for _ in 0..iterations {
            black_box(check(black_box(&inputs[next])));
            next += 1;
            if next == inputs.len() {
                next = 0;
            }
        }
        start.elapsed()
    };

    // Warm up, and make rounds long enough for the clock not to matter.
    let mut batch = 64;
    while round(batch) < Duration::from_millis(5) {
        batch *= 2;
    }

    let (mut iterations, mut spent) = (0, Duration::ZERO);
    while spent < BUDGET {
        spent += round(batch);
        iterations += batch;
    }
    (iterations, spent.as_nanos() as f64 / iterations as f64)
}

fn main() {
    let mut args = env::args().skip(1);
    let dir = args.next().expect("usage: bench <inputs dir> [count] [procs]");
    let count: usize = args.next().map_or(1, |n| n.parse().expect("count"));
    let procs = args.next().map_or(String::new(), |n| format!("-{n}"));

    let mut files: Vec<_> = fs::read_dir(&dir)
        .expect("readable inputs dir")
        .map(|entry| entry.unwrap().path())
        .filter(|path| path.extension().is_some_and(|ext| ext == "bin"))
        .collect();
    files.sort();

    println!("goos: {}\ngoarch: {}", env::consts::OS, env::consts::ARCH);
    for _ in 0..count {
        for file in &files {
            // "<SQLi|XSS>.<workload>.bin"
            let name = file.file_stem().unwrap().to_str().unwrap();
            let (kind, workload) = name.split_once('.').expect("<kind>.<workload>.bin");
            let inputs = load(file);
            let (iterations, ns) = match kind {
                "SQLi" => time(&inputs, |s| libperfusion::sqli(s).is_some()),
                "XSS" => time(&inputs, libperfusion::xss),
                _ => panic!("unknown detection {kind}"),
            };
            println!("Benchmark{kind}/{workload}{procs}\t{iterations}\t{ns:.1} ns/op");
        }
    }
}
